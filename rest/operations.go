package rest

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
)

// Action performs an operation using the request context.
type Action[T any] func(context.Context) (T, error)

// Validation holds an optional code and the ordered field and object errors
// supplied by the consumer, for example "name: Required.". A zero value is valid.
type Validation struct {
	Code    *string
	Details []string
}

// Create writes 201 with the created resource or writes an error response.
// An invalid validation code returns an error before invoking action or writing HTTP.
func Create[T any](w http.ResponseWriter, r *http.Request, validation Validation, action Action[T], logger *slog.Logger) error {
	return runAction(w, r, logger, "creation", http.StatusCreated, validation, action, "REST creation returned null")
}

// GetAll writes 200 with a list. A non-nil empty slice is encoded as [].
// A nil slice is an unexpected failure.
func GetAll[T any](w http.ResponseWriter, r *http.Request, query Action[[]T], logger *slog.Logger) {
	items, err := query(r.Context())
	respond(w, r, logger, "list query", http.StatusOK, jsonList(items), err, "REST list query returned null")
}

// Execute writes a 2xx response with the action result, including a null result.
// Invalid status or validation code returns an error before invoking action or writing HTTP.
func Execute[T any](w http.ResponseWriter, r *http.Request, status int, validation Validation, action Action[T], logger *slog.Logger) error {
	if status < 200 || status >= 300 || status == http.StatusNoContent || status == http.StatusResetContent {
		return errors.New("REST execution requires a 2xx status that permits a body")
	}
	return runAction(w, r, logger, "operation", status, validation, action, "")
}

func runAction[T any](w http.ResponseWriter, r *http.Request, logger *slog.Logger, operation string, status int, validation Validation, action Action[T], nullDiagnostic string) error {
	var code string
	if validation.Code != nil {
		code = *validation.Code
		if isBlank(code) {
			return errors.New("a validation code must not be blank")
		}
	}
	if len(validation.Details) > 0 {
		writeResponse(w, http.StatusBadRequest, response{
			Message: "Validation failed",
			Code:    code,
			Errors:  validation.Details,
		})
		return nil
	}
	value, err := action(r.Context())
	respond(w, r, logger, operation, status, value, err, nullDiagnostic)
	return nil
}
