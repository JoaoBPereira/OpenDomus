package routes

import (
	"net/http"
	"time"

	"od/internal/models"
	"od/internal/parse"
)

// locationBody is the body sent by the phone apps; the numbers may arrive as numbers or as strings
type locationBody struct {
	Tid       any `json:"tid"`
	Lat       any `json:"lat"`
	Lon       any `json:"lon"`
	Acc       any `json:"acc"`
	Alt       any `json:"alt"`
	Speed     any `json:"speed"`
	Timestamp any `json:"timestamp"`
}

func (h *Handlers) registerLocation(mux *http.ServeMux) {
	// POST /location (key in the X-API-Key header) or /location/{apikey} receives the phone location from an Android app (GPSLogger, OwnTracks, HTTP Shortcuts).
	// Body: { tid, lat, lon, acc?, alt?, speed?, timestamp? }
	saveLocation := func(response http.ResponseWriter, request *http.Request) {
		if !hasAPIKey(request, h.Cfg.LocationPostAPIKey) {
			SendMessage(response, http.StatusUnauthorized, "Invalid API key")
			return
		}

		var body locationBody
		if err := ParseBody(request, &body); err != nil {
			SendMessage(response, http.StatusBadRequest, "Invalid request body: "+err.Error())
			return
		}
		if body.Lat == nil || body.Lon == nil {
			SendMessage(response, http.StatusBadRequest, "latitude and longitude are required")
			return
		}
		latitude, latitudeErr := parse.Float(body.Lat)
		longitude, longitudeErr := parse.Float(body.Lon)
		if latitudeErr != nil || longitudeErr != nil || latitude < -90 || latitude > 90 || longitude < -180 || longitude > 180 {
			SendMessage(response, http.StatusBadRequest, "Invalid latitude or longitude values")
			return
		}

		at, err := parse.Timestamp(body.Timestamp)
		if err != nil || at.After(time.Now()) {
			at = time.Now() // a location is better kept with the time it arrived than lost
		}
		tagID, _ := parse.Int(body.Tid)
		accuracy, _ := parse.Float(body.Acc)
		altitude, _ := parse.Float(body.Alt)
		speed, _ := parse.Float(body.Speed)
		location := models.NewTagValueLocation(tagID, latitude, longitude, accuracy, altitude, speed, at)

		if err := h.Tags.SaveTagValueByTagID(request.Context(), tagID, location, at); err != nil {
			SendError(response, err, "Tag not found.", "Error saving location")
			return
		}
		SendJSON(response, http.StatusCreated, true)
	}
	HandleFunc(mux, "POST /location", saveLocation)
	HandleFunc(mux, "POST /location/{apikey}", saveLocation)
}
