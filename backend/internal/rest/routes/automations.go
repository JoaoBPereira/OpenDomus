package routes

import (
	"net/http"

	"od/internal/managers"
	"od/internal/models"
)

func (h *Handlers) registerAutomations(mux *http.ServeMux) {
	HandleFunc(mux, "GET /automations", h.auth.Middleware(func(response http.ResponseWriter, request *http.Request) {
		automations, err := h.Automations.ReadAllFromDB(request.Context())
		if err != nil {
			SendError(response, err, "", "Error fetching automations.")
			return
		}
		SendJSON(response, http.StatusOK, automations)
	}))

	HandleFunc(mux, "GET /automations/{id}", h.auth.Middleware(func(response http.ResponseWriter, request *http.Request) {
		id, ok := ParseIDParam(response, request, "id")
		if !ok {
			return
		}
		automation, err := h.Automations.ReadFromDB(request.Context(), id)
		if err != nil {
			SendError(response, err, "Automation not found.", "Error fetching the automation.")
			return
		}
		SendJSON(response, http.StatusOK, automation)
	}))

	HandleFunc(mux, "POST /automations", h.auth.Middleware(func(response http.ResponseWriter, request *http.Request) {
		automation, ok := parseAutomation(response, request)
		if !ok {
			return
		}
		if !h.maySave(response, request, automation) {
			return
		}
		created, err := h.Automations.CreateInDB(request.Context(), automation)
		if err != nil {
			SendError(response, err, "", "Error creating the automation.")
			return
		}
		SendJSON(response, http.StatusCreated, created)
	}))

	HandleFunc(mux, "PUT /automations/{id}", h.auth.Middleware(func(response http.ResponseWriter, request *http.Request) {
		id, ok := ParseIDParam(response, request, "id")
		if !ok {
			return
		}
		automation, ok := parseAutomation(response, request)
		if !ok {
			return
		}
		if !h.maySave(response, request, automation) || !h.mayChange(response, request, id) {
			return
		}
		updated, err := h.Automations.UpdateInDB(request.Context(), id, automation)
		if err != nil {
			SendError(response, err, "Automation not found.", "Error updating the automation.")
			return
		}
		SendJSON(response, http.StatusOK, updated)
	}))

	HandleFunc(mux, "DELETE /automations/{id}", h.auth.Middleware(func(response http.ResponseWriter, request *http.Request) {
		id, ok := ParseIDParam(response, request, "id")
		if !ok {
			return
		}
		if !h.mayChange(response, request, id) {
			return
		}
		if err := h.Automations.DeleteInDB(request.Context(), id); err != nil {
			SendError(response, err, "Automation not found.", "Error deleting the automation.")
			return
		}
		SendMessage(response, http.StatusOK, "Automation deleted.")
	}))
}

// maySave answers 403 and returns false when only an admin may save the automation
func (h *Handlers) maySave(response http.ResponseWriter, request *http.Request, automation *models.Automation) bool {
	if User(request).Role == "admin" || h.Automations.IsThermostatOverride(automation) {
		return true
	}
	SendMessage(response, http.StatusForbidden, "Only an admin can do this.")
	return false
}

// mayChange is maySave for the automation that is in the database
func (h *Handlers) mayChange(response http.ResponseWriter, request *http.Request, id int) bool {
	if User(request).Role == "admin" {
		return true
	}
	automation, err := h.Automations.ReadFromDB(request.Context(), id)
	if err != nil {
		SendError(response, err, "Automation not found.", "Error fetching the automation.")
		return false
	}
	return h.maySave(response, request, automation)
}

// parseAutomation reads and validates the body (the automation itself, without wrapper)
func parseAutomation(response http.ResponseWriter, request *http.Request) (*models.Automation, bool) {
	var automation models.Automation
	if err := ParseBody(request, &automation); err != nil {
		SendMessage(response, http.StatusBadRequest, "Invalid request body: "+err.Error())
		return nil, false
	}
	if err := managers.ValidateAutomation(&automation); err != nil {
		SendMessage(response, http.StatusBadRequest, err.Error())
		return nil, false
	}
	return &automation, true
}
