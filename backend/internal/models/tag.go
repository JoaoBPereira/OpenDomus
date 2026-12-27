package models

import (
	"encoding/json"
	"sync"
)

// Tag is a row of the tag table: one value read from a device, with its last reading
type Tag struct {
	ID               int      `json:"id"`
	Name             string   `json:"name"`
	Type             string   `json:"type"`
	ValueType        string   `json:"valueType"`    // one of the ValueType constants
	ValueStorage     string   `json:"valueStorage"` // StorageInsert or StorageUpdate
	Config           string   `json:"config"`
	DeviceID         int      `json:"deviceId"`
	PeriodicityCount int      `json:"periodicityCount"`
	ExpiresIn        int      `json:"expiresIn"` // days
	Enabled          bool     `json:"enabled"`
	DisplayIn        []string `json:"displayIn"`

	DeviceName        string `json:"deviceName,omitempty"`
	DevicePeriodicity string `json:"devicePeriodicity,omitempty"`

	// LatestValue is the most recent value seen for this tag. It is exported for the JSON
	// encoder; read it with GetLatestValue() and write it with SetLatestValue(), since the devices
	// update it from their own goroutines.
	LatestValue      TagValue `json:"latestTagValue"`
	latestValueMutex sync.Mutex
}

// Value types: the table that stores the values of the tag
const (
	ValueTypeFloat    = "tagvaluefloat"
	ValueTypeBoolean  = "tagvalueboolean"
	ValueTypeLocation = "tagvaluelocation"
)

// Value storages: every value is a new row, or the newest row is replaced
const (
	StorageInsert = "insert"
	StorageUpdate = "update"
)

// ShouldStore says whether the value of the given run is stored: the first run and then every
// PeriodicityCount runs (0 means every run)
func (tag *Tag) ShouldStore(runCount int) bool {
	every := 1
	if tag.PeriodicityCount > 0 {
		every = tag.PeriodicityCount
	}
	return runCount == 1 || runCount%every == 0
}

// SetLatestValue keeps the value when it is newer than the current one
func (tag *Tag) SetLatestValue(value TagValue) {
	tag.latestValueMutex.Lock()
	defer tag.latestValueMutex.Unlock()

	if tag.LatestValue == nil || tag.LatestValue.GetTime().Before(value.GetTime()) {
		tag.LatestValue = value
	}
}

// GetLatestValue returns the most recent value, or nil when the tag has none
func (tag *Tag) GetLatestValue() TagValue {
	tag.latestValueMutex.Lock()
	defer tag.latestValueMutex.Unlock()

	return tag.LatestValue
}

// MarshalJSON holds the lock while the encoder reads LatestValue
func (tag *Tag) MarshalJSON() ([]byte, error) {
	tag.latestValueMutex.Lock()
	defer tag.latestValueMutex.Unlock()

	type fields Tag // without the methods, so this one is not called again
	return json.Marshal((*fields)(tag))
}
