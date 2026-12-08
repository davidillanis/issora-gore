package rest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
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
	if err != nil {
		writeFailure(w, r, logger, operation, err)
		return
	}
	data, err := json.Marshal(value)
	if err != nil {
		writeFailure(w, r, logger, operation, fmt.Errorf("encode %s result: %w", operation, err))
		return
	}
	if nullDiagnostic != "" && bytes.Equal(data, []byte("null")) {
		writeFailure(w, r, logger, operation, errors.New(nullDiagnostic))
		return
	}
	writeResponse(w, status, response{Success: true, Message: "Successful operation", Data: data})
}

func writeFailure(w http.ResponseWriter, r *http.Request, logger *slog.Logger, operation string, err error) {
	if public := asPublicError(err); public != nil {
		writeResponse(w, public.status, response{Message: public.message, Code: public.code, Errors: public.details})
		return
	}
	if errors.Is(err, ErrNotFound) {
		writeMissing(w)
		return
	}
	writeInternalFailure(w, r, logger, "REST "+operation+" failed", err)
}

func asPublicError(err error) *PublicError {
	var public *PublicError
	if errors.As(err, &public) && public != nil && public.status >= 400 && public.status <= 499 {
		return public
	}
	return nil
}

func writeMissing(w http.ResponseWriter) {
	writeResponse(w, http.StatusNotFound, response{Message: notFoundMessage, Errors: []string{notFoundMessage}})
}

func writeInternalFailure(w http.ResponseWriter, r *http.Request, logger *slog.Logger, message string, err error) {
	if logger == nil {
		logger = slog.Default()
	}
	logger.ErrorContext(r.Context(), message, "error", err)
	writeResponse(w, http.StatusInternalServerError, response{
		Message: "Internal server error",
		Errors:  []string{"An error has occurred"},
	})
}

func writeResponse(w http.ResponseWriter, status int, body response) {
	// Data is either nil or the output of a successful json.Marshal.
	payload, _ := json.Marshal(body)
	writeJSON(w, status, payload)
}

func writeJSON(w http.ResponseWriter, status int, payload []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(payload)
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
