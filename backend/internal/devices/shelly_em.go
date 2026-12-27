package devices

import (
	"context"

	"od/internal/models"
)

type shellyEMStatus struct {
	Emeters []shellyMeter `json:"emeters"`
}

// ShellyEM is a Shelly EM energy meter
type ShellyEM struct {
	models.DeviceFields
	poller
}

// NewShellyEM builds the device and starts reading it
func NewShellyEM(deps Deps, fields models.DeviceFields) (*ShellyEM, error) {
	device := &ShellyEM{DeviceFields: fields}
	device.init(deps, fields.ID)
	if err := device.start(fields.Periodicity, device.poll); err != nil {
		return nil, err
	}
	return device, nil
}

func (device *ShellyEM) poll(ctx context.Context) {
	var status shellyEMStatus
	if device.readJSON(ctx, device.Fields(), "/status", &status) {
		device.recordMeters(ctx, func(config *shellyEmeterConfig) (float64, bool) { return meterValue(status.Emeters, config) })
	}
}
