package devices

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"od/internal/models"
)

// st1820Components maps the tag types to the virtual components of the thermostat; Shelly.GetStatus
// leaves those out, so they are read with Shelly.GetComponents
var st1820Components = map[string]string{
	"temperature":       "number:201",
	"humidity":          "number:200",
	"targetTemperature": "number:202",
	"heating":           "boolean:203", // C1C2 relay
	"enabled":           "boolean:202",
	"childLock":         "boolean:201",
	"antiFreeze":        "boolean:200",
}

// Shelly.GetComponents answer: {"components": [{"key": "number:201", "status": {"value": 19.9}, "config": {"min": 0, "max": 100}}, ...]}
type st1820ComponentsAnswer struct {
	Components []st1820Component `json:"components"`
}

type st1820Component struct {
	Key    string `json:"key"`
	Status struct {
		Value any `json:"value"`
	} `json:"status"`
	Config struct {
		Min float64 `json:"min"`
		Max float64 `json:"max"`
	} `json:"config"`
}

const st1820TargetID = 202 // number:202

// ErrTargetOutOfRange is returned by SetTargetTemperature for a temperature the thermostat does not take
var ErrTargetOutOfRange = errors.New("target temperature out of range")

// refreshDelay is the wait between setting the target temperature and reading the tags again
const refreshDelay = 3 * time.Second

// ST1820 is a Starlight (LinkedGo) ST1820 floor heating thermostat running the Shelly Gen3 firmware
type ST1820 struct {
	models.DeviceFields
	poller
}

// NewST1820 builds the device and starts reading it
func NewST1820(deps Deps, fields models.DeviceFields) (*ST1820, error) {
	device := &ST1820{DeviceFields: fields}
	device.init(deps, fields.ID)
	if err := device.start(fields.Periodicity, device.poll); err != nil {
		return nil, err
	}
	return device, nil
}

// call runs an RPC method of the thermostat and decodes its answer into result, when there is one
func (device *ST1820) call(ctx context.Context, method string, params map[string]any, result any) error {
	request, err := json.Marshal(params)
	if err != nil {
		return err
	}
	body, _, err := device.deps.HTTP.Post(ctx, "http://"+device.URL+"/rpc/"+method, string(request), map[string]string{"Content-Type": "application/json"})
	if err != nil {
		return fmt.Errorf("%w: %s", err, body)
	}
	if result == nil {
		return nil
	}
	return json.Unmarshal(body, result)
}

// components reads the virtual components by key
func (device *ST1820) components(ctx context.Context) (map[string]st1820Component, error) {
	var answer st1820ComponentsAnswer
	if err := device.call(ctx, "Shelly.GetComponents", map[string]any{"dynamic_only": true}, &answer); err != nil {
		return nil, err
	}
	components := map[string]st1820Component{}
	for _, component := range answer.Components {
		components[component.Key] = component
	}
	return components, nil
}

func (device *ST1820) poll(ctx context.Context) {
	components, err := device.components(ctx)
	if err != nil {
		slog.Error("st1820: reading the components failed", "device", device.Name, "host", device.URL, "err", err)
		return
	}
	slog.Debug("st1820: components", "device", device.Name, "host", device.URL, "components", components)

	now := time.Now()
	for _, tag := range device.tags {
		value := components[st1820Components[tag.Type]].Status.Value
		if value == nil {
			continue
		}
		device.record(ctx, tag, value, now)
	}
}

// SetsTarget reports whether the node is an HTTP request that sets the target temperature of this
// thermostat and does nothing else. The body has to be exactly the one below, so that no other JSON
// the thermostat would read differently gets through.
func (device *ST1820) SetsTarget(node models.AutomationNode) bool {
	type numberSet struct {
		ID    int     `json:"id"`
		Value float64 `json:"value"`
	}
	var body numberSet
	if json.Unmarshal([]byte(node.Body), &body) != nil {
		return false
	}
	expected, err := json.Marshal(numberSet{ID: st1820TargetID, Value: body.Value})
	for name, value := range node.Headers {
		if name != "Content-Type" || value != "application/json" {
			return false
		}
	}
	return err == nil && node.Body == string(expected) && node.Type == models.NodeHTTP && node.At == nil &&
		node.Method == "POST" && node.URL == "http://"+device.URL+"/rpc/Number.Set"
}

// SetTargetTemperature sets the target temperature of the thermostat. It also saves the tag, which
// would otherwise keep the old target until the next poll, and reads all the tags again after
// refreshDelay, when the relay has reacted to the new target.
func (device *ST1820) SetTargetTemperature(ctx context.Context, temperature float64) error {
	components, err := device.components(ctx)
	if err != nil {
		return err
	}
	// the user can change the range on the thermostat
	limits := components[st1820Components["targetTemperature"]].Config
	if temperature < limits.Min || temperature > limits.Max {
		return fmt.Errorf("%w: it must be between %v and %v", ErrTargetOutOfRange, limits.Min, limits.Max)
	}
	if err := device.call(ctx, "Number.Set", map[string]any{"id": st1820TargetID, "value": temperature}, nil); err != nil {
		return err
	}
	slog.Info("st1820: target temperature set", "device", device.Name, "host", device.URL, "temperature", temperature)
	time.AfterFunc(refreshDelay, device.job.Run) // does nothing once the device is stopped

	for _, tag := range device.tags {
		if tag.Type != "targetTemperature" {
			continue
		}
		if err := device.deps.Tags.SaveTagValue(ctx, tag, temperature, time.Now(), true); err != nil {
			slog.Error("saving tag value failed", "tag", tag.Name, "err", err)
		}
	}
	return nil
}
