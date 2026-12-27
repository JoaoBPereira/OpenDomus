// Package managers holds the application services: they own the state loaded from the database
// (tags, devices) and the scheduled jobs. Only they, the logger and the app use the postgres package.
package managers

import "errors"

// ErrNotFound is returned when a row does not exist; the REST handlers map it to 404
var ErrNotFound = errors.New("not found")

// ErrInvalid is wrapped by the errors caused by what the caller sent; the REST handlers map it to 400
// and show its text
var ErrInvalid = errors.New("invalid request")

// ErrInvalidCredentials is returned by UsersManager.Login for an unknown user or a wrong password
var ErrInvalidCredentials = errors.New("invalid credentials")
