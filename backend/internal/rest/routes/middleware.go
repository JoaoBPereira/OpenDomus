package routes

import (
	"cmp"
	"context"
	"crypto/subtle"
	"net/http"
	"strings"
)

type contextKey string

const userContextKey contextKey = "user"

// Middleware checks the JWT of the request (Authorization: Bearer <token> header, or the `token`
// cookie) and attaches its payload to the request context (see User)
func (auth *Auth) Middleware(next http.HandlerFunc) http.HandlerFunc {
	return func(response http.ResponseWriter, request *http.Request) {
		token := ""
		if header := request.Header.Get("Authorization"); header != "" {
			if _, bearer, found := strings.Cut(header, " "); found {
				token = bearer
			}
		}
		if token == "" {
			if cookie, err := request.Cookie("token"); err == nil {
				token = cookie.Value
			}
		}
		if token == "" {
			SendMessage(response, http.StatusUnauthorized, "No token, authorization denied")
			return
		}

		payload, err := auth.VerifyToken(token)
		if err != nil {
			SendMessage(response, http.StatusUnauthorized, "Invalid token")
			return
		}
		next(response, request.WithContext(context.WithValue(request.Context(), userContextKey, payload)))
	}
}

// User returns the token payload of an authenticated request, or nil
func User(request *http.Request) *TokenPayload {
	user, _ := request.Context().Value(userContextKey).(*TokenPayload)
	return user
}

// Admin is Middleware for the routes that only the admin role may use
func (auth *Auth) Admin(next http.HandlerFunc) http.HandlerFunc {
	return auth.Middleware(func(response http.ResponseWriter, request *http.Request) {
		if User(request).Role != "admin" {
			SendMessage(response, http.StatusForbidden, "Only an admin can do this.")
			return
		}
		next(response, request)
	})
}

// hasAPIKey checks the key of a device or phone: the X-API-Key header, or the end of the path for
// those that cannot send headers. Without a configured key nothing gets in.
func hasAPIKey(request *http.Request, key string) bool {
	sent := cmp.Or(request.PathValue("apikey"), request.Header.Get("X-API-Key"))
	return key != "" && subtle.ConstantTimeCompare([]byte(sent), []byte(key)) == 1
}
