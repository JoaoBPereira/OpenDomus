package devices

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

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
	body, _, err := device.deps.HTTP.Get(ctx, "http://"+device.URL+"/status")
	if err != nil {
		slog.Error("shelly plug s: status request failed", "device", device.Name, "host", device.URL, "err", err)
		return
	}
	slog.Debug("shelly plug s: status", "device", device.Name, "host", device.URL, "body", string(body))

	var status shellyPlugStatus
	if err := json.Unmarshal(body, &status); err != nil {
		slog.Error("shelly plug s: invalid status answer", "device", device.Name, "host", device.URL, "err", err)
		return
	}

	now := time.Now()
	for _, tag := range device.tags {
		if tag.Type != "currentPower" && tag.Type != "totalPower" {
			continue
		}
		config, err := parseShellyTagConfig(tag)
		if err != nil {
			slog.Error("shelly plug s: invalid tag config", "tag", tag.ID, "err", err)
			continue
		}
		if config.Emeter == nil {
			continue
		}
		value, found := meterValue(status.Meters, config.Emeter)
		if !found || (value == 0 && config.Emeter.Type == "total") {
			continue // a total of 0 is a Shelly glitch, not a reset
		}
		device.record(ctx, tag, value, now)
	}
}
