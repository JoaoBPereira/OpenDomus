package devices

import (
	"context"
	"log/slog"
	"time"

	"od/internal/models"
)

type shelly1PMStatus struct {
	Meters         []shellyMeter `json:"meters"`
	ExtTemperature map[string]struct {
		TC *float64 `json:"tC"`
	} `json:"ext_temperature"`
}

// Shelly1PM is a Shelly 1 PM relay with its external temperature sensors
type Shelly1PM struct {
	models.DeviceFields
	poller
}

// NewShelly1PM builds the device and starts reading it
func NewShelly1PM(deps Deps, fields models.DeviceFields) (*Shelly1PM, error) {
	device := &Shelly1PM{DeviceFields: fields}
	device.init(deps, fields.ID)
	if err := device.start(fields.Periodicity, device.poll); err != nil {
		return nil, err
	}
	return device, nil
}

func (device *Shelly1PM) poll(ctx context.Context) {
	var status shelly1PMStatus
	if !device.readJSON(ctx, device.Fields(), "/status", &status) {
		return
	}
	device.recordMeters(ctx, func(config *shellyEmeterConfig) (float64, bool) { return meterValue(status.Meters, config) })

	now := time.Now()
	for _, tag := range device.tags {
		if tag.Type != "temperature" {
			continue
		}
		config, err := parseShellyTagConfig(tag)
		if err != nil || config.Temperature == nil {
			continue // recordMeters logged the invalid ones
		}
		sensor := status.ExtTemperature[config.Temperature.Index.String()]
		if sensor.TC == nil {
			slog.Error("shelly 1pm: no temperature from the sensor with that index", "host", device.URL, "index", config.Temperature.Index.String())
			continue
		}
		device.record(ctx, tag, *sensor.TC, now)
	}
}
