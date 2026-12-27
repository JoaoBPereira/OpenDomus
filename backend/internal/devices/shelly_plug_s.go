package devices

import (
	"context"

	"od/internal/models"
)

type shellyPlugStatus struct {
	Meters []shellyMeter `json:"meters"`
}

// ShellyPlugS is a first generation Shelly Plug S
type ShellyPlugS struct {
	shellyPlug
}

// NewShellyPlugS builds the device and starts reading it
func NewShellyPlugS(deps Deps, fields models.DeviceFields) (*ShellyPlugS, error) {
	device := &ShellyPlugS{shellyPlug{DeviceFields: fields}}
	device.init(deps, fields.ID)
	if err := device.start(fields.Periodicity, device.poll); err != nil {
		return nil, err
	}
	return device, nil
}

func (device *ShellyPlugS) poll(ctx context.Context) {
	var status shellyPlugStatus
	if device.readJSON(ctx, device.Fields(), "/status", &status) {
		device.recordMeters(ctx, func(config *shellyEmeterConfig) (float64, bool) { return meterValue(status.Meters, config) })
	}
}
