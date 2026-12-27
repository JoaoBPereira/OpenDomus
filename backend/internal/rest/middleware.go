package rest

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"od/internal/rest/routes"
)

// Middleware wraps a handler
type Middleware func(next http.Handler) http.Handler

// Recover logs a panic in a handler and answers 500 instead of stopping the process
func Recover() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
			defer func() {
				if recovered := recover(); recovered != nil {
					slog.Error("unhandled panic in handler", "route", request.Pattern, "panic", recovered)
					routes.SendMessage(response, http.StatusInternalServerError, "Internal server error")
				}
			}()
			next.ServeHTTP(response, request)
		})
	}
}

// Helmet sets the security headers the helmet package sets by default
func Helmet() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
			headers := response.Header()
			headers.Set("Content-Security-Policy", "default-src 'self';base-uri 'self';font-src 'self' https: data:;form-action 'self';frame-ancestors 'self';img-src 'self' data:;object-src 'none';script-src 'self';script-src-attr 'none';style-src 'self' https: 'unsafe-inline';upgrade-insecure-requests")
			headers.Set("Cross-Origin-Opener-Policy", "same-origin")
			headers.Set("Cross-Origin-Resource-Policy", "same-origin")
			headers.Set("Origin-Agent-Cluster", "?1")
			headers.Set("Referrer-Policy", "no-referrer")
			headers.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
			headers.Set("X-Content-Type-Options", "nosniff")
			headers.Set("X-DNS-Prefetch-Control", "off")
			headers.Set("X-Download-Options", "noopen")
			headers.Set("X-Frame-Options", "SAMEORIGIN")
			headers.Set("X-Permitted-Cross-Domain-Policies", "none")
			headers.Set("X-XSS-Protection", "0")
			next.ServeHTTP(response, request)
		})
	}
}

// Body reads the whole request body before the handler runs: one larger than maxBytes is 413, and one
// that does not arrive within timeout is given up. The server has no ReadTimeout, which would also
// end the long answers of /mcp.
func Body(maxBytes int64, timeout time.Duration) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
			if request.Body == nil || request.Body == http.NoBody {
				next.ServeHTTP(response, request)
				return
			}
			connection := http.NewResponseController(response)
			connection.SetReadDeadline(time.Now().Add(timeout))
			body, err := io.ReadAll(http.MaxBytesReader(response, request.Body, maxBytes))
			if err != nil {
				// the deadline stays: the server may still read the rest of the body before it closes
				response.Header().Set("Connection", "close")
			}

			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				routes.SendMessage(response, http.StatusRequestEntityTooLarge, "The request body is too large.")
				return
			}
			if err != nil {
				routes.SendMessage(response, http.StatusBadRequest, "The request body could not be read.")
				return
			}
			connection.SetReadDeadline(time.Time{})
			request.Body = io.NopCloser(bytes.NewReader(body))
			next.ServeHTTP(response, request)
		})
	}
}

// CORS allows the given origins; an empty list allows every origin
func CORS(allowedOrigins []string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
			origin := request.Header.Get("Origin")
			if len(allowedOrigins) == 0 {
				response.Header().Set("Access-Control-Allow-Origin", "*")
			} else if origin != "" && slices.Contains(allowedOrigins, origin) {
				response.Header().Set("Access-Control-Allow-Origin", origin)
				response.Header().Add("Vary", "Origin")
			}

			if request.Method == http.MethodOptions { // preflight
				response.Header().Set("Access-Control-Allow-Methods", "GET,HEAD,PUT,PATCH,POST,DELETE")
				if requestHeaders := request.Header.Get("Access-Control-Request-Headers"); requestHeaders != "" {
					response.Header().Set("Access-Control-Allow-Headers", requestHeaders)
					response.Header().Add("Vary", "Access-Control-Request-Headers")
				}
				response.Header().Set("Content-Length", "0")
				response.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(response, request)
		})
	}
}
