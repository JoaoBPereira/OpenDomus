package routes

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"od/internal/models"
	"od/internal/schedule"
)

// Request body validation. Each Validate() returns the first problem found as the message for
// the 400 response, or "" when the body is valid. Optional fields are pointers, so a missing
// field can be told apart from an empty one.

// LoginSchema is the body of POST /login
type LoginSchema struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// Validate returns the first problem, or ""
func (schema *LoginSchema) Validate() string {
	if message := checkString(&schema.Username, "username", true, 1, 64); message != "" {
		return message
	}
	return checkString(&schema.Password, "password", true, 1, 128)
}

// DeviceSchema is a device as sent by the back office
type DeviceSchema struct {
	Type        *string `json:"type"`
	URL         *string `json:"url"`
	Name        *string `json:"name"`
	Periodicity *string `json:"periodicity"`
	Enabled     *bool   `json:"enabled"`
	Config      *string `json:"config"`
}

// DeviceBody is the body of POST and PUT /devices
type DeviceBody struct {
	Device *DeviceSchema `json:"device"`
}

// Validate returns the first problem, or ""
func (body *DeviceBody) Validate() string {
	if body.Device == nil {
		return "device: Invalid input: expected object, received undefined"
	}
	return body.Device.validate()
}

// validate checks the fields; type and name are required, also on an update since it writes every column
func (device *DeviceSchema) validate() string {
	if message := checkString(device.Type, "type", true, 1, 50); message != "" {
		return message
	}
	if message := checkString(device.URL, "url", false, 0, 255); message != "" {
		return message
	}
	if message := checkString(device.Name, "name", true, 1, 100); message != "" {
		return message
	}
	if message := checkString(device.Periodicity, "periodicity", false, 0, 50); message != "" {
		return message
	}
	if periodicity := deref(device.Periodicity); periodicity != "" {
		if err := schedule.Validate(periodicity); err != nil {
			return "periodicity: " + err.Error()
		}
	}
	return checkString(device.Config, "config", false, 0, 500)
}

// ToDevice converts the validated body into the device columns. Fields that were not sent are empty.
func (device *DeviceSchema) ToDevice() *models.DeviceFields {
	return &models.DeviceFields{
		Type:        deref(device.Type),
		URL:         deref(device.URL),
		Name:        deref(device.Name),
		Periodicity: deref(device.Periodicity),
		Enabled:     deref(device.Enabled),
		Config:      deref(device.Config),
	}
}

// TagSchema is a tag as sent by the back office
type TagSchema struct {
	Name             *string  `json:"name"`
	Type             *string  `json:"type"`
	ValueType        *string  `json:"valueType"`
	ValueStorage     *string  `json:"valueStorage"`
	Config           *string  `json:"config"`
	DeviceID         *int     `json:"deviceId"`
	PeriodicityCount *int     `json:"periodicityCount"`
	ExpiresIn        *int     `json:"expiresIn"`
	Enabled          *bool    `json:"enabled"`
	DisplayIn        []string `json:"displayIn"`
}

// TagBody is the body of POST and PUT /tags
type TagBody struct {
	Tag *TagSchema `json:"tag"`
}

// Validate returns the first problem, or ""
func (body *TagBody) Validate() string {
	if body.Tag == nil {
		return "tag: Invalid input: expected object, received undefined"
	}
	return body.Tag.validate()
}

// validate checks the fields; name, type, valueType, valueStorage and deviceId (0: no device) are
// required, also on an update since it writes every column
func (tag *TagSchema) validate() string {
	if message := checkString(tag.Name, "name", true, 1, 100); message != "" {
		return message
	}
	if message := checkString(tag.Type, "type", true, 1, 20); message != "" {
		return message
	}
	if message := checkEnum(tag.ValueType, "valueType", true, []string{models.ValueTypeFloat, models.ValueTypeBoolean, models.ValueTypeLocation}); message != "" {
		return message
	}
	if message := checkEnum(tag.ValueStorage, "valueStorage", true, []string{models.StorageInsert, models.StorageUpdate}); message != "" {
		return message
	}
	if message := checkString(tag.Config, "config", false, 0, 500); message != "" {
		return message
	}
	if message := checkInt(tag.DeviceID, "deviceId", true, 0); message != "" {
		return message
	}
	if message := checkInt(tag.PeriodicityCount, "periodicityCount", false, 0); message != "" {
		return message
	}
	return checkInt(tag.ExpiresIn, "expiresIn", false, 0)
}

// ToTag converts the validated body into a Tag. Fields that were not sent are empty / 0.
func (tag *TagSchema) ToTag() *models.Tag {
	displayIn := tag.DisplayIn
	if displayIn == nil {
		displayIn = []string{}
	}
	return &models.Tag{
		Name:             deref(tag.Name),
		Type:             deref(tag.Type),
		ValueType:        deref(tag.ValueType),
		ValueStorage:     deref(tag.ValueStorage),
		Config:           deref(tag.Config),
		DeviceID:         deref(tag.DeviceID),
		PeriodicityCount: deref(tag.PeriodicityCount),
		ExpiresIn:        deref(tag.ExpiresIn),
		Enabled:          deref(tag.Enabled),
		DisplayIn:        displayIn,
	}
}

// deref returns *pointer, or the zero value when the pointer is nil
func deref[T any](pointer *T) T {
	if pointer == nil {
		var zero T
		return zero
	}
	return *pointer
}

// ---- field checks, with messages in the style of zod ----

func checkString(value *string, name string, required bool, minLength int, maxLength int) string {
	if value == nil {
		if required {
			return name + ": Invalid input: expected string, received undefined"
		}
		return ""
	}
	if utf8.RuneCountInString(*value) < minLength {
		return fmt.Sprintf("%s: Too small: expected string to have >=%d characters", name, minLength)
	}
	if utf8.RuneCountInString(*value) > maxLength {
		return fmt.Sprintf("%s: Too big: expected string to have <=%d characters", name, maxLength)
	}
	return ""
}

func checkInt(value *int, name string, required bool, minimum int) string {
	if value == nil {
		if required {
			return name + ": Invalid input: expected number, received undefined"
		}
		return ""
	}
	if *value < minimum {
		return fmt.Sprintf("%s: Too small: expected number to be >=%d", name, minimum)
	}
	if *value > math.MaxInt32 { // the integer columns are 32 bits
		return fmt.Sprintf("%s: Too big: expected number to be <=%d", name, math.MaxInt32)
	}
	return ""
}

func checkEnum(value *string, name string, required bool, allowed []string) string {
	expected := `"` + strings.Join(allowed, `"|"`) + `"`
	if value == nil {
		if required {
			return fmt.Sprintf("%s: Invalid option: expected one of %s", name, expected)
		}
		return ""
	}
	if !slices.Contains(allowed, *value) {
		return fmt.Sprintf("%s: Invalid option: expected one of %s", name, expected)
	}
	return ""
}
