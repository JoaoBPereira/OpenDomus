package managers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"od/internal/config"
	"od/internal/devices"
	"od/internal/httpclient"
	"od/internal/models"
	"od/internal/postgres"
	"od/internal/renault"
)

// DevicesManager builds the devices of the device table and keeps them running
type DevicesManager struct {
	cfg  *config.Config
	db   *postgres.DB
	deps devices.Deps
	// one for every car and reload, so the wait after a rejected login is not forgotten
	renault *renault.Client

	lifecycle sync.Mutex // one Start, Stop or reload at a time
	started   bool

	mutex   sync.RWMutex // devices is replaced (never changed in place) while handlers and jobs read it
	devices []models.Device
}

// NewDevicesManager builds the manager and has it restart the devices whose tags change
func NewDevicesManager(cfg *config.Config, db *postgres.DB, tags *TagsManager, http *httpclient.Client) *DevicesManager {
	manager := &DevicesManager{cfg: cfg, db: db, deps: devices.Deps{Tags: tags, HTTP: http}, renault: renault.NewClient(cfg.Renault, http), devices: []models.Device{}}
	tags.OnTagsChanged(manager.reloadDevice)
	return manager
}

// Start builds one device per row of the device table and starts their polling. A row whose
// device cannot be built (unknown type, invalid periodicity) is logged and skipped.
func (manager *DevicesManager) Start(ctx context.Context) error {
	manager.lifecycle.Lock()
	defer manager.lifecycle.Unlock()

	rows, err := manager.ReadAllDevicesFromDB(ctx)
	if err != nil {
		return fmt.Errorf("loading devices: %w", err)
	}
	manager.stopAll()

	list := []models.Device{}
	for _, fields := range rows {
		if device := manager.startDevice(fields); device != nil {
			list = append(list, device)
		}
	}
	manager.setDevices(list)
	manager.started = true
	slog.Info("devices started", "count", len(list), "rows", len(rows))
	return nil
}

// startDevice builds the device of a row, or logs why it is skipped and returns nil
func (manager *DevicesManager) startDevice(fields models.DeviceFields) models.Device {
	// checked before building: constructors start polling right away
	if !fields.Enabled {
		slog.Warn("device skipped because it is disabled", "id", fields.ID, "name", fields.Name, "type", fields.Type)
		return nil
	}
	device, err := manager.newDevice(fields)
	if err != nil {
		slog.Warn("device skipped", "id", fields.ID, "name", fields.Name, "type", fields.Type, "err", err)
		return nil
	}
	return device
}

// reloadDevice restarts one device after its row or one of its tags changed. A failure is only
// logged: the change is already saved.
func (manager *DevicesManager) reloadDevice(ctx context.Context, id int) {
	manager.lifecycle.Lock()
	defer manager.lifecycle.Unlock()
	if !manager.started {
		return
	}

	var rows []models.DeviceFields
	if err := manager.db.QueryInto(ctx, &rows, "SELECT "+deviceColumns+" FROM public.device WHERE id = $1", id); err != nil {
		// still restarted, with the fields it has: its tags in memory may be new ones
		slog.Error("reading the device failed, it keeps its old settings", "id", id, "err", err)
		rows = nil
		for _, device := range manager.Devices() {
			if device.Fields().ID == id {
				rows = append(rows, *device.Fields())
			}
		}
	}
	list := []models.Device{}
	for _, device := range manager.Devices() {
		if device.Fields().ID == id {
			device.Stop()
			continue
		}
		list = append(list, device)
	}
	if len(rows) > 0 {
		if device := manager.startDevice(rows[0]); device != nil {
			list = append(list, device)
		}
	}
	manager.setDevices(list)
	slog.Info("device reloaded", "id", id)
}

// Stop ends the polling of every device
func (manager *DevicesManager) Stop() {
	manager.lifecycle.Lock()
	defer manager.lifecycle.Unlock()
	manager.stopAll()
	manager.started = false
}

func (manager *DevicesManager) stopAll() {
	for _, device := range manager.Devices() {
		device.Stop()
	}
	manager.setDevices([]models.Device{})
}

func (manager *DevicesManager) setDevices(list []models.Device) {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	manager.devices = list
}

// Devices returns the running devices
func (manager *DevicesManager) Devices() []models.Device {
	manager.mutex.RLock()
	defer manager.mutex.RUnlock()
	return manager.devices
}

// PowerDevice returns the device with the given id when it is a power device, or nil
func (manager *DevicesManager) PowerDevice(deviceID int) models.PowerDevice {
	for _, device := range manager.Devices() {
		if device.Fields().ID == deviceID {
			powerDevice, _ := device.(models.PowerDevice)
			return powerDevice
		}
	}
	return nil
}

// build turns the typed result of a constructor into the Device interface, keeping a nil error in step with a nil device
func build[D models.Device](device D, err error) (models.Device, error) {
	if err != nil {
		return nil, err
	}
	return device, nil
}

func (manager *DevicesManager) newDevice(fields models.DeviceFields) (models.Device, error) {
	deps := manager.deps
	switch fields.Type {
	case "Shelly 1":
		return build(devices.NewShelly1PM(deps, fields))
	case "Shelly EM":
		return build(devices.NewShellyEM(deps, fields))
	case "Shelly Plug S":
		return build(devices.NewShellyPlugS(deps, fields))
	case "Shelly Plus Plug S", "Shelly Gen3 Plug S", "Shelly Plug M Gen3":
		return build(devices.NewShellyPlusGen3PlugS(deps, fields))
	case "Starlight ST1820":
		return build(devices.NewST1820(deps, fields))
	case "NOUS A1T":
		return build(devices.NewNousA1T(deps, fields))
	case "EcoForest":
		return build(devices.NewEcoForest(deps, fields, manager.cfg.EcoForestAuth))
	case "Rohan Air":
		return build(devices.NewRohanAir(deps, fields, manager.cfg.RohanAirTuyaID, manager.cfg.RohanAirTuyaKey))
	case "SNZB-02D":
		return devices.NewSNZB02D(deps, fields), nil
	case "Renault":
		return build(devices.NewRenault(deps, fields, manager.renault))
	case "":
		return nil, errors.New("device has no type")
	}
	return nil, fmt.Errorf("unknown device type %q", fields.Type)
}

// deviceColumns reads the nullable columns as empty values, so the rows scan into DeviceFields
const deviceColumns = "id, COALESCE(type, '') AS type, COALESCE(url, '') AS url, COALESCE(name, '') AS name, COALESCE(periodicity, '') AS periodicity, COALESCE(enabled, false) AS enabled, COALESCE(config, '') AS config"

// ReadAllDevicesFromDB returns every row, also the disabled devices
func (manager *DevicesManager) ReadAllDevicesFromDB(ctx context.Context) ([]models.DeviceFields, error) {
	var rows []models.DeviceFields
	err := manager.db.QueryInto(ctx, &rows, "SELECT "+deviceColumns+" FROM public.device ORDER BY id")
	return rows, err
}

// CreateDeviceInDB saves a new device and starts it when it is enabled
func (manager *DevicesManager) CreateDeviceInDB(ctx context.Context, fields *models.DeviceFields) (*models.DeviceFields, error) {
	var rows []models.DeviceFields
	err := manager.db.QueryInto(ctx, &rows, "INSERT INTO public.device (type, url, name, periodicity, enabled, config) VALUES ($1, $2, $3, $4, $5, $6) RETURNING "+deviceColumns,
		fields.Type, fields.URL, fields.Name, fields.Periodicity, fields.Enabled, fields.Config)
	if err != nil {
		return nil, err
	}
	manager.reloadDevice(context.WithoutCancel(ctx), rows[0].ID)
	return &rows[0], nil
}

// UpdateDeviceInDB saves the device and restarts it
func (manager *DevicesManager) UpdateDeviceInDB(ctx context.Context, id int, fields *models.DeviceFields) (*models.DeviceFields, error) {
	var rows []models.DeviceFields
	err := manager.db.QueryInto(ctx, &rows, "UPDATE public.device SET type = $1, url = $2, name = $3, periodicity = $4, enabled = $5, config = $6 WHERE id = $7 RETURNING "+deviceColumns,
		fields.Type, fields.URL, fields.Name, fields.Periodicity, fields.Enabled, fields.Config, id)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	manager.reloadDevice(context.WithoutCancel(ctx), rows[0].ID)
	return &rows[0], nil
}
