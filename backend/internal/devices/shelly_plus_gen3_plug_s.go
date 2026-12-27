package devices

import (
	"context"
	"encoding/json"

	"od/internal/models"
)

// Shelly.GetStatus answers one object per component: {"switch:0": {"apower": 12.3, "aenergy": {"total": 456.7}}, "sys": {...}, ...}
type shellyGen3Status map[string]json.RawMessage

type shellyGen3Switch struct {
	APower  *float64 `json:"apower"`
	AEnergy struct {
		Total *float64 `json:"total"`
	} `json:"aenergy"`
}

// ShellyPlusGen3PlugS is a Shelly plug with the RPC API: Plus Plug S, Gen3 Plug S and Plug M Gen3
type ShellyPlusGen3PlugS struct {
	shellyPlug
}

// NewShellyPlusGen3PlugS builds the device and starts reading it
func NewShellyPlusGen3PlugS(deps Deps, fields models.DeviceFields) (*ShellyPlusGen3PlugS, error) {
	device := &ShellyPlusGen3PlugS{shellyPlug{DeviceFields: fields}}
	device.init(deps, fields.ID)
	if err := device.start(fields.Periodicity, device.poll); err != nil {
		return nil, err
	}
	return device, nil
}

func (device *ShellyPlusGen3PlugS) poll(ctx context.Context) {
	var status shellyGen3Status
	if device.readJSON(ctx, device.Fields(), "/rpc/Shelly.GetStatus", &status) {
		device.recordMeters(ctx, func(config *shellyEmeterConfig) (float64, bool) { return switchValue(status, config) })
	}
}

// switchValue reads the power or total of the "switch:<index>" component the config points at
func switchValue(status shellyGen3Status, config *shellyEmeterConfig) (float64, bool) {
	raw, exists := status["switch:"+config.Index.String()]
	if !exists {
		return 0, false
	}
	var switchStatus shellyGen3Switch
	if err := json.Unmarshal(raw, &switchStatus); err != nil {
		return 0, false
	}
	return powerOrTotal(config, switchStatus.APower, switchStatus.AEnergy.Total)
}
