package rest

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
)

// LegacyLookup preserves the legacy lookup envelope. A found result can carry
// null data, as with a Java Optional.empty(); false found produces 404.
func LegacyLookup[T any](resolve Resolver[T], logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		value, found, err := resolve(r.Context(), r.PathValue("id"))
		if err == nil && !found {
			err = ErrNotFound
		}
		writeLegacyResult(w, r, http.StatusOK, "Successful operation", value, err, logger)
	}
}

// LegacyList writes a raw JSON array, or a bodyless 204 for a nil or empty slice.
func LegacyList[T any](w http.ResponseWriter, r *http.Request, items []T, logger *slog.Logger) {
	if len(items) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	payload, err := json.Marshal(jsonList(items))
	if err != nil {
		writeLegacyFailure(w, r, logger, err)
		return
	}
	writeJSON(w, http.StatusOK, payload)
}

// LegacyQueryList preserves the asyncList HTTP contract. The query runs in
// the handler's goroutine; a nil result without an error produces 500.
func LegacyQueryList[T any](w http.ResponseWriter, r *http.Request, query Action[[]T], logger *slog.Logger) {
	items, err := query(r.Context())
	if err == nil && items == nil {
		err = errors.New("legacy list query returned null")
	}
	if err != nil {
		writeLegacyFailure(w, r, logger, err)
		return
	}
	LegacyList(w, r, items, logger)
}

// LegacyActionOptions supplies the existing route's success status, optional
// custom message and ordered validation details.
type LegacyActionOptions struct {
	Status           int
	Message          *string
	ValidationErrors []string
}

// LegacyExecute runs an action under the legacy envelope. A nil result is
// allowed. The consumer supplies the status of its original Java overload.
func LegacyExecute[T any](w http.ResponseWriter, r *http.Request, options LegacyActionOptions, action Action[T], logger *slog.Logger) error {
	if options.Status < 200 || options.Status > 599 {
		return errors.New("legacy action requires an HTTP final status")
	}
	if len(options.ValidationErrors) > 0 {
		writeResponse(w, http.StatusBadRequest, response{
			Message: "Validation failed", Errors: options.ValidationErrors,
		})
		return nil
	}
	message := "Successful operation"
	if options.Message != nil {
		message = *options.Message
	}
	value, err := action(r.Context())
	writeLegacyResult(w, r, options.Status, message, value, err, logger)
	return nil
}

func writeLegacyResult[T any](w http.ResponseWriter, r *http.Request, status int, message string, value T, err error, logger *slog.Logger) {
	if err != nil {
		writeLegacyFailure(w, r, logger, err)
		return
	}
	if status == http.StatusNoContent || status == http.StatusResetContent || status == http.StatusNotModified {
		w.WriteHeader(status)
		return
	}
	data, err := json.Marshal(value)
	if err != nil {
		writeLegacyFailure(w, r, logger, err)
		return
	}
	writeResponse(w, status, response{Success: true, Message: message, Data: data})
}

func writeLegacyFailure(w http.ResponseWriter, r *http.Request, logger *slog.Logger, err error) {
	if public := asPublicError(err); public != nil && public.legacy {
		writeResponse(w, public.status, response{Message: public.message, Errors: public.details})
		return
	}
	if errors.Is(err, ErrNotFound) {
		writeMissing(w)
		return
	}
	writeInternalFailure(w, r, logger, "REST operation failed", err)
}
