// Package devices holds one type per kind of device of the house. A device polls its hardware on
// the periodicity of its row in the device table (a cron expression) and hands the readings to
// the TagStore.
package devices

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	"od/internal/httpclient"
	"od/internal/models"
	"od/internal/schedule"
)

// TagStore is what the devices need from the TagsManager
type TagStore interface {
	TagsByDeviceID(deviceID int) []*models.Tag
	SaveTagValue(ctx context.Context, tag *models.Tag, value any, at time.Time, store bool) error
}

// Deps is what every device is built with
type Deps struct {
	Tags TagStore
	HTTP *httpclient.Client
}

// runTimeout bounds one polling run: the requests to the device and the database writes
const runTimeout = 30 * time.Second

// poller is embedded by the devices that poll their hardware. It runs poll on the cron expression
// of the device, once right away, and counts the runs for Tag.ShouldStore.
type poller struct {
	deps     Deps
	tags     []*models.Tag
	job      *schedule.Job
	runCount atomic.Int64
}

func (p *poller) init(deps Deps, deviceID int) {
	p.deps = deps
	p.tags = deps.Tags.TagsByDeviceID(deviceID)
}

// start polls on the periodicity cron expression, and once right away; an empty periodicity
// means the device is not polled
func (p *poller) start(periodicity string, poll func(ctx context.Context)) error {
	run := func(ctx context.Context) {
		p.runCount.Add(1)
		ctx, cancel := context.WithTimeout(ctx, runTimeout)
		defer cancel()
		poll(ctx)
	}
	if strings.TrimSpace(periodicity) == "" {
		p.job = schedule.NewFunc(func(time.Time) time.Time { return time.Time{} }, run) // only on job.Run
		return nil
	}
	job, err := schedule.New(periodicity, run)
	if err != nil {
		return err
	}
	p.job = job
	go job.Run()
	return nil
}

// Stop ends the polling, also the run that is going
func (p *poller) Stop() {
	p.job.Stop()
}

// readJSON decodes the answer of the device to a GET of the path. A failure is logged and returns false.
func (p *poller) readJSON(ctx context.Context, fields *models.DeviceFields, path string, target any) bool {
	log := slog.With("device", fields.Name, "type", fields.Type, "host", fields.URL)
	body, _, err := p.deps.HTTP.Get(ctx, "http://"+fields.URL+path)
	if err != nil {
		log.Error("status request failed", "err", err)
		return false
	}
	log.Debug("status", "body", string(body))
	if err := json.Unmarshal(body, target); err != nil {
		log.Error("invalid status answer", "err", err)
		return false
	}
	return true
}

// record hands the value to the TagStore, which keeps it as the last value of the tag and stores
// it when this run is one that stores (see Tag.ShouldStore)
func (p *poller) record(ctx context.Context, tag *models.Tag, value any, at time.Time) {
	if errors.Is(ctx.Err(), context.Canceled) {
		return // stopped: the tag may not be the one in use any more
	}
	store := tag.ShouldStore(int(p.runCount.Load()))
	if err := p.deps.Tags.SaveTagValue(ctx, tag, value, at, store); err != nil {
		slog.Error("saving tag value failed", "tag", tag.Name, "err", err)
	}
}
