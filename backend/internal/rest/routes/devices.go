package routes

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"od/internal/devices"
	"od/internal/models"
)

func (h *Handlers) registerDevices(mux *http.ServeMux) {
	// The running devices (only the common fields: the tags and jobs are not serialized)
	HandleFunc(mux, "GET /getDevices", h.auth.Middleware(func(response http.ResponseWriter, request *http.Request) {
		devices := []*models.DeviceFields{}
		for _, device := range h.Devices.Devices() {
			devices = append(devices, device.Fields())
		}
		SendJSON(response, http.StatusOK, devices)
	}))

	// The rows of the device table
	HandleFunc(mux, "GET /devices", h.auth.Middleware(func(response http.ResponseWriter, request *http.Request) {
		devices, err := h.Devices.ReadAllDevicesFromDB(request.Context())
		if err != nil {
			SendError(response, err, "", "Error fetching devices.")
			return
		}
		SendJSON(response, http.StatusOK, devices)
	}))

	HandleFunc(mux, "PUT /devices/{id}", h.auth.Middleware(func(response http.ResponseWriter, request *http.Request) {
		id, ok := ParseIDParam(response, request, "id")
		if !ok {
			return
		}
		var body DeviceUpdateSchema
		if err := ParseBody(request, &body); err != nil {
			SendMessage(response, http.StatusBadRequest, "Invalid request body: "+err.Error())
			return
		}
		if message := body.Validate(); message != "" {
			SendMessage(response, http.StatusBadRequest, message)
			return
		}

		device, err := h.Devices.UpdateDeviceInDB(request.Context(), id, body.Device.ToDevice())
		if err != nil {
			SendError(response, err, fmt.Sprintf("Device with ID %d not found.", id), "Error updating device.")
			return
		}
		SendJSON(response, http.StatusOK, device)
	}))

	HandleFunc(mux, "POST /devices", h.auth.Middleware(func(response http.ResponseWriter, request *http.Request) {
		var body DeviceCreateSchema
		if err := ParseBody(request, &body); err != nil {
			SendMessage(response, http.StatusBadRequest, "Invalid request body: "+err.Error())
			return
		}
		if message := body.Validate(); message != "" {
			SendMessage(response, http.StatusBadRequest, message)
			return
		}

		device, err := h.Devices.CreateDeviceInDB(request.Context(), body.Device.ToDevice())
		if err != nil {
			SendError(response, err, "", "Error creating device.")
			return
		}
		SendJSON(response, http.StatusCreated, device)
	}))
}

// thermostatTimeout bounds the requests to the thermostat of one API call
const thermostatTimeout = 15 * time.Second

func (h *Handlers) registerST1820(mux *http.ServeMux) {
	// Sets the target temperature: {"temperature": 21.5}
	HandleFunc(mux, "POST /devices/{id}/targetTemperature", h.auth.Middleware(func(response http.ResponseWriter, request *http.Request) {
		thermostat, ok := h.thermostat(response, request)
		if !ok {
			return
		}
		var body struct {
			Temperature *float64 `json:"temperature"`
		}
		if err := ParseBody(request, &body); err != nil || body.Temperature == nil {
			SendMessage(response, http.StatusBadRequest, "Body must be {\"temperature\": <number>}.")
			return
		}
		ctx, cancel := context.WithTimeout(request.Context(), thermostatTimeout)
		defer cancel()
		if err := thermostat.SetTargetTemperature(ctx, *body.Temperature); err != nil {
			sendThermostatError(response, err)
			return
		}
		SendMessage(response, http.StatusOK, "Target temperature set.")
	}))
}

// thermostat returns the running ST1820 of the {id} parameter. Answers the error and returns false when there is none.
func (h *Handlers) thermostat(response http.ResponseWriter, request *http.Request) (*devices.ST1820, bool) {
	id, ok := ParseIDParam(response, request, "id")
	if !ok {
		return nil, false
	}
	for _, device := range h.Devices.Devices() {
		if device.Fields().ID != id {
			continue
		}
		thermostat, isThermostat := device.(*devices.ST1820)
		if !isThermostat {
			SendMessage(response, http.StatusBadRequest, fmt.Sprintf("Device %d is not a Starlight ST1820.", id))
		}
		return thermostat, isThermostat
	}
	SendMessage(response, http.StatusNotFound, fmt.Sprintf("Device with ID %d not found.", id))
	return nil, false
}

func sendThermostatError(response http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, devices.ErrTargetOutOfRange):
		SendMessage(response, http.StatusBadRequest, err.Error())
	default:
		slog.Error("thermostat request failed", "err", err)
		SendMessage(response, http.StatusBadGateway, "The thermostat refused or did not answer.")
	}
}
