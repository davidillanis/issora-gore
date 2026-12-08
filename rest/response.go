package rest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
)

const notFoundMessage = "Resource not found"

type response struct {
	Success bool            `json:"isSuccess"`
	Message string          `json:"message"`
	Code    string          `json:"code,omitempty"`
	Errors  []string        `json:"errors"`
	Data    json.RawMessage `json:"data"`
}

func respond[T any](w http.ResponseWriter, r *http.Request, logger *slog.Logger, operation string, status int, value T, err error, nullDiagnostic string) {
	failureMessage := "REST " + operation + " failed"
	if err != nil {
		writeFailure(w, r, logger, failureMessage, err)
		return
	}
	data, err := json.Marshal(value)
	if err != nil {
		writeInternalFailure(w, r, logger, failureMessage, fmt.Errorf("encode %s result: %w", operation, err))
		return
	}
	if nullDiagnostic != "" && bytes.Equal(data, []byte("null")) {
		writeInternalFailure(w, r, logger, failureMessage, errors.New(nullDiagnostic))
		return
	}
	writeResponse(w, r, logger, status, response{Success: true, Message: "Successful operation", Data: data})
}

func writeFailure(w http.ResponseWriter, r *http.Request, logger *slog.Logger, message string, err error) {
	var input *requestError
	if errors.As(err, &input) && input != nil {
		if input.status == http.StatusUnsupportedMediaType && len(input.mediaTypes) > 0 {
			types := strings.Join(input.mediaTypes, ", ")
			w.Header().Set("Accept", types)
			if r.Method == http.MethodPatch {
				w.Header().Set("Accept-Patch", types)
			}
		}
		writeResponse(w, r, logger, input.status, input.body)
		return
	}
	if public := asPublicError(err); public != nil {
		writeResponse(w, r, logger, public.status, response{Message: public.message, Code: public.code, Errors: public.details})
		return
	}
	if errors.Is(err, ErrNotFound) {
		writeMissing(w, r, logger)
		return
	}
	writeInternalFailure(w, r, logger, message, err)
}

func asPublicError(err error) *PublicError {
	var public *PublicError
	if errors.As(err, &public) && public != nil && public.status >= 400 && public.status <= 499 {
		return public
	}
	return nil
}

func writeMissing(w http.ResponseWriter, r *http.Request, logger *slog.Logger) {
	writeResponse(w, r, logger, http.StatusNotFound, response{Message: notFoundMessage, Errors: []string{notFoundMessage}})
}

func writeInternalFailure(w http.ResponseWriter, r *http.Request, logger *slog.Logger, message string, err error) {
	if logger == nil {
		logger = slog.Default()
	}
	logger.ErrorContext(r.Context(), message, "error", err)
	writeResponse(w, r, logger, http.StatusInternalServerError, response{
		Message: "Internal server error",
		Errors:  []string{"An error has occurred"},
	})
}

func writeResponse(w http.ResponseWriter, r *http.Request, logger *slog.Logger, status int, body response) {
	// Data is either nil or the output of a successful json.Marshal.
	payload, _ := json.Marshal(body)
	w.Header().Del("Content-Length")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if _, err := w.Write(payload); err != nil {
		if logger == nil {
			logger = slog.Default()
		}
		logger.ErrorContext(r.Context(), "REST response write failed", "status", status, "error", err)
	}
}

// jsonList retains normal slice encoding while ensuring byte lists are arrays.
func jsonList[T any](items []T) any {
	if items == nil || reflect.TypeFor[T]().Kind() != reflect.Uint8 {
		return items
	}
	elements := make([]*T, len(items))
	for i := range items {
		elements[i] = &items[i]
	}
	return elements
}
