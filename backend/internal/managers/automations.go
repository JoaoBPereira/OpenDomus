package managers

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"od/internal/config"
	"od/internal/devices"
	"od/internal/httpclient"
	"od/internal/models"
	"od/internal/postgres"
	"od/internal/schedule"
)

// AutomationsManager runs the enabled automations. A graph is evaluated when one of its timers
// (cron, sunrise or sunset) fires, when a tag of one of its tagValueFloat/tagValueBoolean triggers
// gets a value, and when a waitCheck delay ends. An action runs when its input becomes true (not
// again while it stays true), and on every timer or waitCheck firing that makes it true.
// A waitCheck starts its delay when its input becomes true (or on a timer firing that makes it
// true); a new rise while the delay runs does not start another one.
type AutomationsManager struct {
	cfg     *config.Config
	db      *postgres.DB
	tags    *TagsManager
	devices *DevicesManager
	http    *httpclient.Client

	mutex   sync.Mutex // timers and tag values evaluate from their own goroutines
	running []*runningAutomation
	turns   map[string]<-chan struct{} // by target: closed when the last action queued for it ends, see turnFor
}

type runningAutomation struct {
	models.Automation
	jobs    []*schedule.Job
	wasOn   map[string]bool        // inputs of the actions and waitChecks on the last evaluation
	waits   map[string]*time.Timer // waitCheck delays running
	stopped bool
	ran     map[string]bool // one-time actions that worked ("timer/action"), used only by runOneTime
}

func newRunningAutomation(automation models.Automation) *runningAutomation {
	return &runningAutomation{Automation: automation, wasOn: map[string]bool{}, waits: map[string]*time.Timer{}, ran: map[string]bool{}}
}

// NewAutomationsManager builds the manager
func NewAutomationsManager(cfg *config.Config, db *postgres.DB, tags *TagsManager, devices *DevicesManager, http *httpclient.Client) *AutomationsManager {
	return &AutomationsManager{cfg: cfg, db: db, tags: tags, devices: devices, http: http, turns: map[string]<-chan struct{}{}}
}

// Start loads the enabled automations and schedules their timers. An automation that fails to
// start is logged and skipped, so one bad row does not stop the others.
func (manager *AutomationsManager) Start(ctx context.Context) error {
	automations, err := manager.ReadAllFromDB(ctx)
	if err != nil {
		return err
	}

	manager.mutex.Lock()
	for _, automation := range automations {
		manager.startOne(automation)
	}
	// An action whose input was already true in the values loaded from the database was done before
	// the restart. The waits are left out: one that was running has to start again.
	for _, running := range manager.running {
		results := evaluateGraph(running.Graph, "", manager.tags.LoadedValue)
		for _, node := range running.Graph.Nodes {
			if isAction(node.Type) {
				running.wasOn[node.ID] = results[node.ID].input
			}
		}
	}
	started := slices.Clone(manager.running)
	manager.mutex.Unlock()
	slog.Info("automations started", "count", len(started))

	// The devices are already polled: act on what changed since the values were loaded
	for _, running := range started {
		manager.evaluate(running, "", "", "start")
	}
	return nil
}

// startOne runs the automation when it is enabled. The caller holds the mutex.
func (manager *AutomationsManager) startOne(automation models.Automation) {
	if !automation.Enabled {
		return
	}
	if err := validateGraph(automation.Graph); err != nil {
		slog.Error("automation skipped", "id", automation.ID, "name", automation.Name, "err", err)
		return
	}
	running := newRunningAutomation(automation)
	manager.running = append(manager.running, running)
	if isOneTime(automation.Graph) {
		go manager.runOneTime(running, nil)
		return
	}
	for _, node := range automation.Graph.Nodes {
		if job := manager.scheduleNode(running, node); job != nil {
			running.jobs = append(running.jobs, job)
		}
	}
}

// scheduleNode starts the job that fires a timer, sunrise or sunset node. The other nodes have
// none, and a node that cannot be scheduled is logged and skipped: both return nil.
func (manager *AutomationsManager) scheduleNode(running *runningAutomation, node models.AutomationNode) *schedule.Job {
	fire := func(context.Context) { manager.evaluate(running, node.ID, "", "") }

	switch node.Type {
	case models.NodeTimer:
		job, err := schedule.New(node.Cron, fire)
		if err != nil {
			slog.Error("automation timer skipped", "id", running.ID, "node", node.ID, "err", err)
			return nil
		}
		return job

	case models.NodeSunrise, models.NodeSunset:
		lat, lon := manager.cfg.Latitude, manager.cfg.Longitude
		if lat == 0 && lon == 0 {
			slog.Warn("automation sun trigger skipped, LATITUDE and LONGITUDE are not set", "id", running.ID, "node", node.ID)
			return nil
		}
		next := func(after time.Time) time.Time {
			return nextSunEvent(lat, lon, node.Type == models.NodeSunrise, node.OffsetMinutes, after)
		}
		slog.Info("automation sun trigger", "automation", running.Name, "node", node.ID, "next", next(time.Now()).Format("2006-01-02 15:04"))
		return schedule.NewFunc(next, fire)
	}
	return nil
}

// Stop ends the timers and the waits of every automation
func (manager *AutomationsManager) Stop() {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	for _, running := range manager.running {
		running.stop()
	}
	manager.running = nil
}

func (running *runningAutomation) stop() {
	for _, job := range running.jobs {
		job.Cancel() // not Stop: the caller holds the mutex evaluate waits for, and stopped ends it
	}
	for _, wait := range running.waits {
		wait.Stop()
	}
	running.stopped = true
}

// stopOne stops one automation; the others keep their delays and states. The caller holds the mutex.
func (manager *AutomationsManager) stopOne(id int) {
	manager.running = slices.DeleteFunc(manager.running, func(running *runningAutomation) bool {
		if running.ID != id {
			return false
		}
		running.stop()
		return true
	})
}

// TagValueChanged evaluates the automations that watch the tag (TagsManager calls it)
func (manager *AutomationsManager) TagValueChanged(tagID int) {
	manager.mutex.Lock()
	watching := []*runningAutomation{}
	for _, running := range manager.running {
		for _, node := range running.Graph.Nodes {
			if watchesTag(node.Type) && node.TagID == tagID {
				watching = append(watching, running)
				break
			}
		}
	}
	manager.mutex.Unlock()

	for _, running := range watching {
		manager.evaluate(running, "", "", manager.tagName(tagID)+" changed")
	}
}

// newRunID is a short temporary id that ties together the logs of one automation run
func newRunID() string {
	return fmt.Sprintf("%06x", rand.Uint32()&0xffffff)
}

// evaluate runs the graph once, runs the actions and starts the waits it decides, and logs one
// line when it did something. firedNode is the timer, sunrise, sunset or waitCheck that fired (""
// for a tag change, which says why in cause). runID is the id shown in the logs: empty starts a
// new run, a waitCheck firing passes the id of the run that started the wait so the chain keeps
// one id.
func (manager *AutomationsManager) evaluate(running *runningAutomation, firedNode string, runID string, cause string) {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()

	if running.stopped {
		return
	}
	delete(running.waits, firedNode) // a wait that fired is over
	if runID == "" {
		runID = newRunID()
	}
	log := slog.With("run", runID)
	fired := firedNode != ""

	results := evaluateGraph(running.Graph, firedNode, manager.lastValue)

	done := []string{}
	for _, node := range running.Graph.Nodes {
		name := manager.nodeName(node)
		if node.ID == firedNode {
			cause = name + " fired"
		}
		isWait := node.Type == models.NodeWaitCheck
		if !isAction(node.Type) && !isWait {
			continue
		}
		on, wasOn := results[node.ID].input, running.wasOn[node.ID]
		running.wasOn[node.ID] = on

		switch {
		case !on:
		case isWait:
			// a waitCheck starts when its input becomes true, or on a timer or other wait firing while
			// it is true. Its own delay ending does not start it again, or a lasting match would
			// repeat every delay; neither does a rise while its delay runs.
			rise := !wasOn || (fired && firedNode != node.ID)
			if rise && running.waits[node.ID] == nil {
				running.waits[node.ID] = time.AfterFunc(time.Duration(node.DelaySeconds)*time.Second, func() {
					manager.evaluate(running, node.ID, runID, "")
				})
				done = append(done, "started "+name)
			}
		case fired || !wasOn:
			// an action runs when its input becomes true, and again on every timer or wait firing
			// while it is true
			run := manager.turnFor(node)
			go run(func() { manager.runAction(log.With("node", node.ID), node, running.Name+": "+name) })
			done = append(done, name)
		}
	}
	if len(done) > 0 {
		log.Info(running.Name+": run", "cause", cause, "did", strings.Join(done, ", "))
	}
}

// turnFor puts an action in the queue of what it acts on (a device, a host, WhatsApp): the function it
// returns waits for the earlier ones, so an "on" that takes long never lands after the "off" that
// followed it. The function has to be called. The caller holds the mutex.
func (manager *AutomationsManager) turnFor(node models.AutomationNode) func(action func()) {
	target := node.Type
	switch node.Type {
	case models.NodeDevice:
		target = fmt.Sprint("device ", node.DeviceID)
	case models.NodeHTTP:
		if address, err := url.Parse(node.URL); err == nil {
			target = "host " + address.Host
		}
	}
	earlier := manager.turns[target]
	ended := make(chan struct{})
	manager.turns[target] = ended
	return func(action func()) {
		defer close(ended)
		if earlier != nil {
			<-earlier
		}
		action()
	}
}

func (manager *AutomationsManager) lastValue(tagID int) models.TagValue {
	tag := manager.tags.findTag(tagID)
	if tag == nil {
		return nil
	}
	return tag.GetLatestValue()
}

// runAction does the action; name is "automation: action" in words, used in the logs. A
// failure is logged here and returned.
func (manager *AutomationsManager) runAction(log *slog.Logger, node models.AutomationNode, name string) error {
	ctx, cancel := context.WithTimeout(context.Background(), jobTimeout)
	defer cancel()

	switch node.Type {
	case models.NodeWhatsApp:
		if err := sendWhatsApp(ctx, manager.cfg, manager.http, node.Text); err != nil {
			log.Error(name+": failed", "err", err)
			return err
		}
		log.Info(name + ": sent")
	case models.NodeDevice:
		device := manager.devices.PowerDevice(node.DeviceID)
		if device == nil {
			log.Error(name+": not done, it is not a power device", "device", node.DeviceID)
			return ErrNotFound
		}
		// skip the request when the relay is already in the wanted state; an unknown state still sends it
		on, err := device.RelayOn(ctx)
		if err != nil {
			log.Warn(name+": its state is unknown, sending anyway", "err", err)
		} else if on == node.On {
			log.Info(name + ": nothing sent, it is already " + pick(on, "on - ", "off - "))
			return nil
		}
		turn := device.TurnOff
		if node.On {
			turn = device.TurnOn
		}
		if err := turn(ctx); err != nil {
			log.Error(name+": failed", "err", err)
			return err
		}
		log.Info(name + ": done")
	case models.NodeHTTP:
		_, status, err := manager.http.Do(ctx, cmp.Or(node.Method, http.MethodGet), node.URL, node.Body, node.Headers)
		if err != nil {
			log.Error(name+": failed", "status", status, "err", err)
			return err
		}
		log.Info(name+": done", "status", status)
	}
	return nil
}

// ValidateAutomation is the check of the REST handlers before saving
func ValidateAutomation(automation *models.Automation) error {
	if automation.Name == "" {
		return errors.New("name is required")
	}
	if utf8.RuneCountInString(automation.Name) > 256 {
		return errors.New("name must be 256 characters or fewer")
	}
	return validateGraph(automation.Graph)
}

// IsThermostatOverride reports whether the automation only sets the target of the thermostats on some
// dates, which is what the dashboard saves. Any user may save one; the others can call any address and
// switch any device, so they are for an admin.
func (manager *AutomationsManager) IsThermostatOverride(automation *models.Automation) bool {
	for _, node := range automation.Graph.Nodes {
		if !(node.Type == models.NodeTimer && node.At != nil) && !manager.setsThermostat(node) {
			return false
		}
	}
	return true
}

func (manager *AutomationsManager) setsThermostat(node models.AutomationNode) bool {
	for _, device := range manager.devices.Devices() {
		if thermostat, isThermostat := device.(*devices.ST1820); isThermostat && thermostat.SetsTarget(node) {
			return true
		}
	}
	return false
}

const automationColumns = "id, name, enabled, graph"

// ReadAllFromDB returns every automation, also the disabled ones
func (manager *AutomationsManager) ReadAllFromDB(ctx context.Context) ([]models.Automation, error) {
	var rows []models.Automation
	err := manager.db.QueryInto(ctx, &rows, "SELECT "+automationColumns+" FROM public.automation ORDER BY id")
	return rows, err
}

// ReadFromDB returns one automation, or ErrNotFound
func (manager *AutomationsManager) ReadFromDB(ctx context.Context, id int) (*models.Automation, error) {
	var rows []models.Automation
	if err := manager.db.QueryInto(ctx, &rows, "SELECT "+automationColumns+" FROM public.automation WHERE id = $1", id); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	return &rows[0], nil
}

// CreateInDB saves a new automation and starts it when it is enabled
func (manager *AutomationsManager) CreateInDB(ctx context.Context, automation *models.Automation) (*models.Automation, error) {
	return manager.write(ctx, "INSERT INTO public.automation (name, enabled, graph) VALUES ($1, $2, $3::jsonb) RETURNING "+automationColumns, automation)
}

// UpdateInDB saves the automation and restarts it
func (manager *AutomationsManager) UpdateInDB(ctx context.Context, id int, automation *models.Automation) (*models.Automation, error) {
	return manager.write(ctx, "UPDATE public.automation SET name = $1, enabled = $2, graph = $3::jsonb WHERE id = $4 RETURNING "+automationColumns, automation, id)
}

// DeleteInDB deletes the automation and stops it
func (manager *AutomationsManager) DeleteInDB(ctx context.Context, id int) error {
	deleted, err := manager.db.Exec(ctx, "DELETE FROM public.automation WHERE id = $1", id)
	if err != nil {
		return err
	}
	if deleted == 0 {
		return ErrNotFound
	}
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	manager.stopOne(id)
	return nil
}

// write runs an INSERT/UPDATE of an automation and restarts it
func (manager *AutomationsManager) write(ctx context.Context, sql string, automation *models.Automation, extra ...any) (*models.Automation, error) {
	graph, err := json.Marshal(automation.Graph)
	if err != nil {
		return nil, err
	}
	var rows []models.Automation
	args := append([]any{automation.Name, automation.Enabled, string(graph)}, extra...)
	if err := manager.db.QueryInto(ctx, &rows, sql, args...); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	manager.stopOne(rows[0].ID)
	manager.startOne(rows[0])
	return &rows[0], nil
}
