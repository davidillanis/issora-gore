// Package rest provides HTTP response helpers for IssoraCore consumers.
package rest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"unicode"
)

const notFoundMessage = "Resource not found"

// ErrNotFound reports absence without a public detail.
var ErrNotFound = errors.New(notFoundMessage)

// Resolver fetches a resource by ID. A false found value without an error
// represents absence. A non-nil error takes precedence over the other values.
type Resolver[T any] func(ctx context.Context, id string) (value T, found bool, err error)

type response struct {
	Success bool            `json:"isSuccess"`
	Message string          `json:"message"`
	Code    string          `json:"code,omitempty"`
	Errors  []string        `json:"errors"`
	Data    json.RawMessage `json:"data"`
}

// PublicError is a client error whose details may be sent over HTTP.
type PublicError struct {
	status  int
	message string
	code    string
	details []string
}

func (err *PublicError) Error() string { return err.message }

// NewPublicError accepts a 4xx status and an ordered, non-nil details slice.
// A nil code is omitted. A supplied code must contain non-whitespace text.
func NewPublicError(status int, message string, details []string, code *string) (*PublicError, error) {
	if status < 400 || status > 499 {
		return nil, errors.New("public REST errors require a 4xx status")
	}
	if isBlank(message) {
		return nil, errors.New("public REST errors require a non-blank message")
	}
	if details == nil {
		return nil, errors.New("public REST error details must be a non-nil slice")
	}
	for _, detail := range details {
		if isBlank(detail) {
			return nil, errors.New("public REST error details must be non-blank")
		}
	}
	var publicCode string
	if code != nil {
		if isBlank(*code) {
			return nil, errors.New("a public REST error code must not be blank")
		}
		publicCode = *code
	}
	return &PublicError{status: status, message: message, code: publicCode, details: append([]string{}, details...)}, nil
}

// NotFoundWithDetail reports absence with an explicitly public detail.
func NotFoundWithDetail(detail string) *PublicError {
	return publicDetail(http.StatusNotFound, notFoundMessage, detail)
}

// Conflict reports a conflict with an explicitly public detail.
func Conflict(detail string) *PublicError {
	return publicDetail(http.StatusConflict, "Conflict", detail)
}

func publicDetail(status int, message, detail string) *PublicError {
	if isBlank(detail) {
		detail = message
	}
	return &PublicError{status: status, message: message, details: []string{detail}}
}

// isBlank matches Java String.isBlank, which excludes non-breaking spaces.
func isBlank(text string) bool {
	return strings.IndexFunc(text, func(r rune) bool {
		switch r {
		case '\u0085', '\u00a0', '\u2007', '\u202f':
			return true
		default:
			return !unicode.IsSpace(r) && (r < '\x1c' || r > '\x1f')
		}
	}) == -1
}

// Lookup returns a handler for an individual resource. Register it on a
// ServeMux pattern with an {id} wildcard, such as "GET /resources/{id}".
// The request context reaches the resolver unchanged. A nil logger uses slog.Default.
func Lookup[T any](resolve Resolver[T], logger *slog.Logger) http.HandlerFunc {
	if logger == nil {
		logger = slog.Default()
	}
	return func(w http.ResponseWriter, r *http.Request) {
		status, body := lookup(r, resolve, logger)
		payload, err := json.Marshal(body)
		if err != nil {
			status, body = lookupFailure(r, logger, err)
			payload, _ = json.Marshal(body) // The fallback has only fixed strings and null data.
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write(payload)
	}
}

func lookup[T any](r *http.Request, resolve Resolver[T], logger *slog.Logger) (int, response) {
	value, found, err := resolve(r.Context(), r.PathValue("id"))
	if err != nil {
		var public *PublicError
		if errors.As(err, &public) && public != nil && public.status >= 400 && public.status <= 499 {
			return public.status, response{Message: public.message, Code: public.code, Errors: public.details}
		}
		if errors.Is(err, ErrNotFound) {
			return missing()
		}
		return lookupFailure(r, logger, err)
	}
	if !found {
		return missing()
	}

	data, err := json.Marshal(value)
	if err != nil {
		return lookupFailure(r, logger, fmt.Errorf("encode lookup result: %w", err))
	}
	if bytes.Equal(data, []byte("null")) {
		return lookupFailure(r, logger, errors.New("REST lookup returned null for a found resource"))
	}
	return http.StatusOK, response{Success: true, Message: "Successful operation", Data: data}
}

func missing() (int, response) {
	return http.StatusNotFound, response{Message: notFoundMessage, Errors: []string{notFoundMessage}}
}

func lookupFailure(r *http.Request, logger *slog.Logger, err error) (int, response) {
	logger.ErrorContext(r.Context(), "REST lookup failed", "error", err)
	return http.StatusInternalServerError, response{
		Message: "Internal server error",
		Errors:  []string{"An error has occurred"},
	}
}
