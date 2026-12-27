// Package mcp exposes the smart home to MCP clients over Streamable HTTP at /mcp.
package mcp

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"od/internal/managers"
	"od/internal/parse"
)

// sessionTimeout closes the sessions of the clients that left without saying so
const sessionTimeout = time.Hour

// Server holds the MCP server and the HTTP handler that manages its sessions (Mcp-Session-Id header)
type Server struct {
	token   string // empty: /mcp is not served
	tags    *managers.TagsManager
	devices *managers.DevicesManager
	server  *mcpsdk.Server
	handler *mcpsdk.StreamableHTTPHandler
}

// New builds the server
func New(token string, tags *managers.TagsManager, devices *managers.DevicesManager) *Server {
	s := &Server{token: token, tags: tags, devices: devices}
	s.server = s.newServer()
	s.handler = mcpsdk.NewStreamableHTTPHandler(func(*http.Request) *mcpsdk.Server { return s.server }, &mcpsdk.StreamableHTTPOptions{SessionTimeout: sessionTimeout})
	return s
}

// Mount serves the POST, GET and DELETE requests of /mcp on the mux. Without a token it serves
// nothing: /mcp shows where the house is and whether somebody is home.
func (s *Server) Mount(mux *http.ServeMux) {
	if s.token == "" {
		slog.Warn("mcp server off, set MCP_AUTH_TOKEN to use it")
		return
	}
	expected := []byte("Bearer " + s.token)
	mux.HandleFunc("/mcp", func(response http.ResponseWriter, request *http.Request) {
		if subtle.ConstantTimeCompare([]byte(request.Header.Get("Authorization")), expected) != 1 {
			response.Header().Set("Content-Type", "application/json; charset=utf-8")
			response.WriteHeader(http.StatusUnauthorized)
			response.Write([]byte(`{"error":"Unauthorized"}`))
			return
		}
		s.handler.ServeHTTP(response, request)
	})
	slog.Info("mcp server mounted", "path", "/mcp")
}

// Close ends the sessions, whose open streams would hold up the shutdown of the HTTP server
func (s *Server) Close() {
	for session := range s.server.Sessions() {
		if err := session.Close(); err != nil {
			slog.Error("closing mcp session failed", "session", session.ID(), "err", err)
		}
	}
}

// maxHistoryRows is the most values one tool answer holds
const maxHistoryRows = 1000

// Inputs of the tools. The jsonschema tags are the parameter descriptions shown to the client.

type tagLatestValueInput struct {
	TagID int `json:"tag_id" jsonschema:"The numeric ID of the tag"`
}

type tagHistoryInput struct {
	TagID int `json:"tag_id" jsonschema:"The numeric ID of the tag"`
	Limit int `json:"limit,omitempty" jsonschema:"Number of records to return (1-100, default 10)"`
}

type tagHistoryBetweenDatesInput struct {
	TagID int    `json:"tag_id" jsonschema:"The numeric ID of the tag"`
	From  string `json:"from" jsonschema:"Start datetime in ISO 8601 format (e.g. 2026-01-01T00:00:00Z)"`
	To    string `json:"to" jsonschema:"End datetime in ISO 8601 format (e.g. 2026-01-31T23:59:59Z)"`
}

func textResult(text string) *mcpsdk.CallToolResult {
	return &mcpsdk.CallToolResult{Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: text}}}
}

func jsonResult(value any) *mcpsdk.CallToolResult {
	text, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return textResult(fmt.Sprint(value))
	}
	return textResult(string(text))
}

// toolError is what the client is told; a cause that is not the fault of the request stays in the log
func toolError(err error, tagID int) error {
	switch {
	case errors.Is(err, managers.ErrNotFound):
		return fmt.Errorf("tag with id %d not found", tagID)
	case errors.Is(err, managers.ErrInvalid):
		return err
	}
	slog.Error("mcp: tool failed", "tag", tagID, "err", err)
	return errors.New("the request failed, see the server log")
}

// noInput is the schema of the tools without parameters: the SDK default omits "properties", which strict clients reject
var noInput = json.RawMessage(`{"type":"object","properties":{}}`)

func (s *Server) newServer() *mcpsdk.Server {
	server := mcpsdk.NewServer(&mcpsdk.Implementation{Name: "od-smart-home", Version: "1.0.0"}, nil)

	mcpsdk.AddTool(server, &mcpsdk.Tool{
		Name:        "list_devices",
		Title:       "List Devices",
		Description: "Returns all registered smart home devices with their id, name, type, enabled state, and URL.",
		InputSchema: noInput,
	}, func(ctx context.Context, request *mcpsdk.CallToolRequest, input any) (*mcpsdk.CallToolResult, any, error) {
		devices := []map[string]any{}
		for _, device := range s.devices.Devices() {
			fields := device.Fields()
			devices = append(devices, map[string]any{"id": fields.ID, "name": fields.Name, "type": fields.Type, "enabled": fields.Enabled, "url": fields.URL})
		}
		return jsonResult(devices), nil, nil
	})

	mcpsdk.AddTool(server, &mcpsdk.Tool{
		Name:        "list_tags",
		Title:       "List Tags",
		Description: "Returns all registered tags with their id, name, type, valueType, and latest value.",
		InputSchema: noInput,
	}, func(ctx context.Context, request *mcpsdk.CallToolRequest, input any) (*mcpsdk.CallToolResult, any, error) {
		tags := []map[string]any{}
		for _, tag := range s.tags.Tags() {
			tags = append(tags, map[string]any{"id": tag.ID, "name": tag.Name, "type": tag.Type, "valueType": tag.ValueType, "latestTagValue": tag.GetLatestValue()})
		}
		return jsonResult(tags), nil, nil
	})

	mcpsdk.AddTool(server, &mcpsdk.Tool{
		Name:        "get_tag_latest_value",
		Title:       "Get Tag Latest Value",
		Description: "Returns the most recent in-memory value for a specific tag.",
	}, func(ctx context.Context, request *mcpsdk.CallToolRequest, input tagLatestValueInput) (*mcpsdk.CallToolResult, any, error) {
		tag, err := s.tags.Tag(ctx, input.TagID)
		if err != nil {
			return nil, nil, toolError(err, input.TagID)
		}
		return jsonResult(map[string]any{"id": tag.ID, "name": tag.Name, "latestTagValue": tag.GetLatestValue()}), nil, nil
	})

	mcpsdk.AddTool(server, &mcpsdk.Tool{
		Name:        "get_tag_history",
		Title:       "Get Tag History",
		Description: "Returns the last N float values for a specific tag (max 100).",
	}, func(ctx context.Context, request *mcpsdk.CallToolRequest, input tagHistoryInput) (*mcpsdk.CallToolResult, any, error) {
		limit := input.Limit
		if limit == 0 {
			limit = 10
		}
		if limit < 1 || limit > 100 {
			return nil, nil, errors.New("limit must be between 1 and 100")
		}
		if _, err := s.tags.Tag(ctx, input.TagID); err != nil {
			return nil, nil, toolError(err, input.TagID)
		}
		rows, err := s.tags.TagValueFloatHistory(ctx, input.TagID, limit, 0)
		if err != nil {
			return nil, nil, toolError(err, input.TagID)
		}
		return jsonResult(rows), nil, nil
	})

	mcpsdk.AddTool(server, &mcpsdk.Tool{
		Name:        "get_tag_history_between_dates",
		Title:       "Get Tag History Between Dates",
		Description: "Returns float values for a specific tag between two dates (max 1000; ask for a shorter range when there are more).",
	}, func(ctx context.Context, request *mcpsdk.CallToolRequest, input tagHistoryBetweenDatesInput) (*mcpsdk.CallToolResult, any, error) {
		from, err := parse.Date(input.From)
		if err != nil {
			return nil, nil, errors.New("from must be a date in ISO 8601 format")
		}
		to, err := parse.Date(input.To)
		if err != nil {
			return nil, nil, errors.New("to must be a date in ISO 8601 format")
		}
		if _, err := s.tags.Tag(ctx, input.TagID); err != nil {
			return nil, nil, toolError(err, input.TagID)
		}
		rows, err := s.tags.TagValueFloatRange(ctx, input.TagID, from, to, maxHistoryRows)
		if err != nil {
			return nil, nil, toolError(err, input.TagID)
		}
		return jsonResult(rows), nil, nil
	})

	return server
}
