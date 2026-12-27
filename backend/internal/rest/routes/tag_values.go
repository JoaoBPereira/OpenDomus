package routes

import (
	"log/slog"
	"math"
	"net/http"
	"strconv"

	"od/internal/managers"
	"od/internal/parse"
)

func sendList[T any](response http.ResponseWriter, rows []T, err error, failed string) {
	if err != nil {
		SendError(response, err, "", failed)
		return
	}
	SendJSON(response, http.StatusOK, rows)
}

// maxIntervalMinutes is a year
const maxIntervalMinutes = 366 * 24 * 60

// parseCount reads the {count} parameter: 1 to 1000, default 1
func parseCount(text string) int {
	return min(max(1, intParam(text, 1)), 1000)
}

// saveTagValue answers the text "true", which is what the devices posting values expect
func (h *Handlers) saveTagValue(response http.ResponseWriter, request *http.Request, id any, value any, timestamp any) {
	tagID, err := parse.Int(id)
	if err != nil || tagID < 0 || tagID > math.MaxInt32 {
		SendMessage(response, http.StatusBadRequest, "Invalid id.")
		return
	}
	at, err := parse.Timestamp(timestamp)
	if err != nil {
		SendMessage(response, http.StatusBadRequest, "Invalid timestamp.")
		return
	}
	if err := h.Tags.SaveTagValueByTagID(request.Context(), tagID, value, at); err != nil {
		SendError(response, err, "Tag not found.", "Error saving the value.")
		return
	}
	SendText(response, http.StatusOK, "true")
}

func (h *Handlers) checkSaveAPIKey(response http.ResponseWriter, request *http.Request) bool {
	if !hasAPIKey(request, h.Cfg.SaveTagValueAPIKey) {
		SendMessage(response, http.StatusUnauthorized, "Invalid API key.")
		return false
	}
	return true
}

func (h *Handlers) registerTagValues(mux *http.ServeMux) {
	// The last value of the tag, or null when it never had one
	latestTagValue := h.auth.Middleware(func(response http.ResponseWriter, request *http.Request) {
		id, ok := ParseIDParam(response, request, "id")
		if !ok {
			return
		}
		value, err := h.Tags.LatestTagValue(request.Context(), id)
		if err != nil {
			SendError(response, err, "Tag not found.", "Error fetching the latest value.")
			return
		}
		SendJSON(response, http.StatusOK, value)
	})
	HandleFunc(mux, "GET /latestTagValueFloat/{id}", latestTagValue)
	HandleFunc(mux, "GET /latestTagValueLocation/{id}", latestTagValue)

	// ?timestamp=... (required)
	HandleFunc(mux, "GET /nearestTagValueFloat/{id}", h.auth.Middleware(func(response http.ResponseWriter, request *http.Request) {
		id, ok := ParseIDParam(response, request, "id")
		if !ok {
			return
		}
		times, ok := parseTimes(response, "timestamp", request.URL.Query().Get("timestamp"))
		if !ok {
			return
		}
		value, err := h.Tags.NearestTagValueFloat(request.Context(), id, times[0])
		if err != nil {
			SendError(response, err, "The tag has no values.", "Error fetching the nearest value.")
			return
		}
		SendJSON(response, http.StatusOK, value)
	}))

	// ?count=1&offset=0 (count 1 to 1000, default 1), newest first
	HandleFunc(mux, "GET /tagValueFloatHistory/{id}", h.auth.Middleware(func(response http.ResponseWriter, request *http.Request) {
		id, ok := ParseIDParam(response, request, "id")
		if !ok {
			return
		}
		query := request.URL.Query()
		offset := max(0, intParam(query.Get("offset"), 0))
		rows, err := h.Tags.TagValueFloatHistory(request.Context(), id, parseCount(query.Get("count")), offset)
		sendList(response, rows, err, "Error fetching values.")
	}))

	// ?timestampBegin=...&timestampEnd=... (both required), oldest first. &changesOnly=true leaves out
	// the values that repeat the one before.
	HandleFunc(mux, "GET /tagValueFloatRange/{id}", h.auth.Middleware(func(response http.ResponseWriter, request *http.Request) {
		id, ok := ParseIDParam(response, request, "id")
		if !ok {
			return
		}
		begin, end, ok := parseRange(response, request)
		if !ok {
			return
		}
		read := h.Tags.TagValueFloatRange
		if request.URL.Query().Get("changesOnly") == "true" {
			read = h.Tags.TagValueFloatChanges
		}
		rows, err := read(request.Context(), id, begin, end, managers.MaxRangeRows)
		sendList(response, rows, err, "Error fetching values.")
	}))

	HandleFunc(mux, "GET /tagValueFloatTimeSeries/{id}/{timestampBegin}/{timestampEnd}/{intervalMinutes}", h.auth.Middleware(func(response http.ResponseWriter, request *http.Request) {
		id, ok := ParseIDParam(response, request, "id")
		if !ok {
			return
		}
		times, ok := parseTimes(response, "timestampBegin", request.PathValue("timestampBegin"), "timestampEnd", request.PathValue("timestampEnd"))
		if !ok {
			return
		}
		intervalMinutes := intParam(request.PathValue("intervalMinutes"), 0)
		if intervalMinutes < 1 || intervalMinutes > maxIntervalMinutes {
			SendMessage(response, http.StatusBadRequest, "intervalMinutes must be a number of minutes, up to a year.")
			return
		}
		rows, err := h.Tags.TagValueFloatTimeSeries(request.Context(), id, times[0], times[1], intervalMinutes)
		sendList(response, rows, err, "Error fetching the time series.")
	}))

	// ?count=1&offset=0 (count 1 to 1000, default 1), newest first
	HandleFunc(mux, "GET /tagValueBooleanHistory/{id}", h.auth.Middleware(func(response http.ResponseWriter, request *http.Request) {
		id, ok := ParseIDParam(response, request, "id")
		if !ok {
			return
		}
		query := request.URL.Query()
		offset := max(0, intParam(query.Get("offset"), 0))
		rows, err := h.Tags.TagValueBooleanHistory(request.Context(), id, parseCount(query.Get("count")), offset)
		sendList(response, rows, err, "Error fetching values.")
	}))

	// ?timestampBegin=...&timestampEnd=... (both required)
	HandleFunc(mux, "GET /powerConsumption/{id}", h.auth.Middleware(func(response http.ResponseWriter, request *http.Request) {
		id, ok := ParseIDParam(response, request, "id")
		if !ok {
			return
		}
		begin, end, ok := parseRange(response, request)
		if !ok {
			return
		}
		consumption, err := h.Tags.PowerConsumption(request.Context(), id, begin, end)
		if err != nil {
			SendError(response, err, "", "Error computing the power consumption.")
			return
		}
		SendJSON(response, http.StatusOK, consumption)
	}))

	HandleFunc(mux, "GET /powerConsumptionNearTimestamp/{timestamp}", h.auth.Middleware(func(response http.ResponseWriter, request *http.Request) {
		times, ok := parseTimes(response, "timestamp", request.PathValue("timestamp"))
		if !ok {
			return
		}
		rows, err := h.Tags.PowerConsumptionNearTimestamp(request.Context(), times[0])
		sendList(response, rows, err, "Error fetching the power consumption.")
	}))

	// ?count=1&offset=0 (count 1 to 1000, default 1), newest first
	HandleFunc(mux, "GET /tagValueLocationHistory/{id}", h.auth.Middleware(func(response http.ResponseWriter, request *http.Request) {
		id, ok := ParseIDParam(response, request, "id")
		if !ok {
			return
		}
		query := request.URL.Query()
		offset := max(0, intParam(query.Get("offset"), 0))
		rows, err := h.Tags.TagValueLocationHistory(request.Context(), id, parseCount(query.Get("count")), offset)
		sendList(response, rows, err, "Error fetching locations.")
	}))

	// ?timestampBegin=...&timestampEnd=... (both required), oldest first
	HandleFunc(mux, "GET /tagValueLocationRange/{id}", h.auth.Middleware(func(response http.ResponseWriter, request *http.Request) {
		id, ok := ParseIDParam(response, request, "id")
		if !ok {
			return
		}
		begin, end, ok := parseRange(response, request)
		if !ok {
			return
		}
		rows, err := h.Tags.TagValueLocationRange(request.Context(), id, begin, end, managers.MaxRangeRows)
		sendList(response, rows, err, "Error fetching locations.")
	}))

	// The API key goes in the X-API-Key header, or at the end of the path for the devices that cannot
	// send headers
	saveFromPath := func(response http.ResponseWriter, request *http.Request) {
		if h.checkSaveAPIKey(response, request) {
			h.saveTagValue(response, request, request.PathValue("id"), request.PathValue("value"), nil)
		}
	}
	HandleFunc(mux, "GET /saveTagValue/{id}/{value}", saveFromPath)
	HandleFunc(mux, "GET /saveTagValue/{id}/{value}/{apikey}", saveFromPath)

	// Body: { id, value, timestamp? }, the timestamp as a date or as Unix seconds or milliseconds
	saveFromBody := func(response http.ResponseWriter, request *http.Request) {
		if !h.checkSaveAPIKey(response, request) {
			return
		}
		var body struct {
			ID        any `json:"id"`
			Value     any `json:"value"`
			Timestamp any `json:"timestamp"`
		}
		if err := ParseBody(request, &body); err != nil {
			SendMessage(response, http.StatusBadRequest, "Invalid request body: "+err.Error())
			return
		}
		slog.Info("tag value posted", "id", body.ID, "value", body.Value, "timestamp", body.Timestamp)
		h.saveTagValue(response, request, body.ID, body.Value, body.Timestamp)
	}
	HandleFunc(mux, "POST /saveTagValue", saveFromBody)
	HandleFunc(mux, "POST /saveTagValue/{apikey}", saveFromBody)

	// Supports query params: ?offset=0&count=1000&tag_id=11 (defaults: offset=0, count=1000, tag_id optional)
	HandleFunc(mux, "GET /tagValueFloat", h.auth.Middleware(func(response http.ResponseWriter, request *http.Request) {
		query := request.URL.Query()
		var tagID *int
		if text := query.Get("tag_id"); text != "" {
			id, err := strconv.ParseInt(text, 10, 32)
			if err != nil {
				SendMessage(response, http.StatusBadRequest, "Invalid tag_id.")
				return
			}
			number := int(id)
			tagID = &number
		}
		page, err := h.Tags.TagValueFloatPage(request.Context(), intParam(query.Get("offset"), 0), intParam(query.Get("count"), 1000), tagID)
		if err != nil {
			SendError(response, err, "", "Error fetching tagValueFloat")
			return
		}
		SendJSON(response, http.StatusOK, page)
	}))
}
