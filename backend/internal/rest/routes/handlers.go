// Package routes holds the HTTP handlers of the REST API.
package routes

import (
	"context"
	"net/http"
	"strings"

	"od/internal/config"
	"od/internal/managers"
	"od/internal/postgres"
)

// Deps is what the handlers need
type Deps struct {
	Cfg         *config.Config
	DB          *postgres.DB // only /logs queries the database directly
	Tags        *managers.TagsManager
	Devices     *managers.DevicesManager
	Automations *managers.AutomationsManager
	Weather     *managers.WeatherIPMAManager
	Users       *managers.UsersManager
	// Restart stops and starts the managers again (POST /restart)
	Restart func(ctx context.Context) error
}

// Handlers are the handlers of every route
type Handlers struct {
	Deps
	auth *Auth
}

// New builds the handlers
func New(deps Deps) *Handlers {
	return &Handlers{Deps: deps, auth: NewAuth(deps.Cfg.JWTSecret)}
}

// Register adds every route to the mux, plus the 404 and 405 answers for everything else
func (h *Handlers) Register(mux *http.ServeMux) {
	h.registerAuth(mux)
	h.registerSystem(mux)
	h.registerTagValues(mux)
	h.registerTags(mux)
	h.registerDevices(mux)
	h.registerST1820(mux)
	h.registerAutomations(mux)
	h.registerLogs(mux)
	h.registerWeather(mux)
	h.registerLocation(mux)

	mux.HandleFunc("/", func(response http.ResponseWriter, request *http.Request) {
		// this pattern takes every method, so the mux never answers 405 by itself
		allowed := []string{}
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete} {
			if _, pattern := mux.Handler(&http.Request{Method: method, Host: request.Host, URL: request.URL}); pattern != "/" {
				allowed = append(allowed, method)
			}
		}
		if len(allowed) > 0 {
			response.Header().Set("Allow", strings.Join(allowed, ", "))
			SendMessage(response, http.StatusMethodNotAllowed, "Method not allowed")
			return
		}
		SendMessage(response, http.StatusNotFound, "Not found")
	})
}
