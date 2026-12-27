package models

import "context"

// Device is implemented by every device type. The common fields live in DeviceFields, which
// every device embeds; Stop ends its polling.
type Device interface {
	Fields() *DeviceFields
	Stop()
}

// DeviceFields are the columns of the device table
type DeviceFields struct {
	ID          int    `json:"id"`
	Type        string `json:"type"`
	URL         string `json:"url"`
	Name        string `json:"name"`
	Periodicity string `json:"periodicity"`
	Enabled     bool   `json:"enabled"`
	Config      string `json:"config"`
}

// Fields makes every device that embeds DeviceFields implement Device
func (fields *DeviceFields) Fields() *DeviceFields {
	return fields
}

// PowerDevice is a device with a relay
type PowerDevice interface {
	Device
	// RelayOn reports whether relay 0 is on; the error says when the status is unknown
	RelayOn(ctx context.Context) (bool, error)
	TurnOn(ctx context.Context) error
	TurnOff(ctx context.Context) error
}
