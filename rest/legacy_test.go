package rest_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/davidillanis/issora-core/rest"
)

func TestLegacyLookupContract(t *testing.T) {
	const notFound = `{"isSuccess":false,"message":"Resource not found","errors":["Resource not found"],"data":null}`
	for _, tc := range []struct {
		id     string
		value  any
		found  bool
		err    error
		status int
		body   string
	}{
		{"17", map[string]int{"id": 17}, true, nil, 200,
			`{"isSuccess":true,"message":"Successful operation","errors":null,"data":{"id":17}}`},
		{"absent", nil, false, nil, 404, notFound},
		{"optional", nil, true, nil, 200,
			`{"isSuccess":true,"message":"Successful operation","errors":null,"data":null}`},
		{"known-missing", nil, false, fmt.Errorf("fixture: %w", rest.ErrNotFound), 404, notFound},
		{"conflict", nil, false, rest.Conflict("fixture"), 409,
			`{"isSuccess":false,"message":"Conflict","errors":["fixture"],"data":null}`},
		{"unexpected", nil, false, errors.New("private fixture"), 500, internalFailure},
	} {
		t.Run(tc.id, func(t *testing.T) {
			var logs strings.Builder
			logger := slog.New(slog.NewTextHandler(&logs, nil))
			mux := http.NewServeMux()
			calls := 0
			mux.Handle("GET /legacy/resources/{id}", rest.LegacyLookup(func(_ context.Context, id string) (any, bool, error) {
				calls++
				if id != tc.id {
					t.Errorf("resolver received %q", id)
				}
				return tc.value, tc.found, tc.err
			}, logger))
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/legacy/resources/"+tc.id, nil))
			checkOperation(t, rec, tc.status, tc.body)
			if calls != 1 {
				t.Errorf("calls = %d, want 1", calls)
			}
			if tc.status == 500 && !strings.Contains(logs.String(), "private fixture") {
				t.Errorf("missing diagnostic in log: %q", logs.String())
			}
		})
	}
}

func TestLegacyListContract(t *testing.T) {
	type product struct {
		ID int `json:"id"`
	}
	for _, tc := range []struct {
		name   string
		items  []product
		status int
	}{
		{"items", []product{{ID: 17}}, 200},
		{"absent", []product{}, 204},
		{"nil", nil, 204},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mux := http.NewServeMux()
			mux.HandleFunc("GET /legacy/catalog", func(w http.ResponseWriter, r *http.Request) {
				rest.LegacyList(w, r, tc.items, nil)
			})
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/legacy/catalog?prefix="+tc.name, nil))
			if tc.status == 200 {
				checkOperation(t, rec, 200, `[{"id":17}]`)
				return
			}
			if rec.Code != 204 || rec.Body.Len() != 0 || rec.Header().Get("Content-Type") != "" {
				t.Errorf("expected bodyless 204, got %d %q %v", rec.Code, rec.Body.String(), rec.Header())
			}
		})
	}
}

func TestLegacyQueryList(t *testing.T) {
	for _, tc := range []struct {
		name   string
		items  []string
		err    error
		status int
		body   string
	}{
		{"items", []string{"tea"}, nil, 200, `["tea"]`},
		{"empty", []string{}, nil, 204, ""},
		{"nil", nil, nil, 500, internalFailure},
		{"missing", nil, rest.NotFoundWithDetail("missing list"), 404,
			`{"isSuccess":false,"message":"Resource not found","errors":["missing list"],"data":null}`},
		{"conflict", nil, fmt.Errorf("wrapped: %w", rest.Conflict("closed")), 409,
			`{"isSuccess":false,"message":"Conflict","errors":["closed"],"data":null}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/legacy/catalog", nil)
			rest.LegacyQueryList(rec, req, func(context.Context) ([]string, error) {
				return tc.items, tc.err
			}, nil)
			if tc.status == 204 {
				if rec.Code != 204 || rec.Body.Len() != 0 {
					t.Errorf("expected bodyless 204, got %d %q", rec.Code, rec.Body.String())
				}
				return
			}
			checkOperation(t, rec, tc.status, tc.body)
		})
	}
}

func TestLegacyActionContract(t *testing.T) {
	custom := "Accepted"
	modern, err := rest.NewPublicError(409, "modern private fixture", []string{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		options rest.LegacyActionOptions
		err     error
		status  int
		calls   int
		body    string
	}{
		{"without data", rest.LegacyActionOptions{Status: 200}, nil, 200, 1,
			`{"isSuccess":true,"message":"Successful operation","errors":null,"data":null}`},
		{"custom success", rest.LegacyActionOptions{Status: 202, Message: &custom}, nil, 202, 1,
			`{"isSuccess":true,"message":"Accepted","errors":null,"data":null}`},
		{"binding errors", rest.LegacyActionOptions{Status: 201, ValidationErrors: []string{"name: Required.", "object: null"}}, nil, 400, 0,
			`{"isSuccess":false,"message":"Validation failed","errors":["name: Required.","object: null"],"data":null}`},
		{"modern public error", rest.LegacyActionOptions{Status: 200}, modern, 500, 1, internalFailure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/legacy/actions", nil)
			calls := 0
			err := rest.LegacyExecute(rec, req, tc.options, func(context.Context) (any, error) {
				calls++
				return nil, tc.err
			}, nil)
			if err != nil {
				t.Fatal(err)
			}
			checkOperation(t, rec, tc.status, tc.body)
			if calls != tc.calls {
				t.Errorf("calls = %d, want %d", calls, tc.calls)
			}
		})
	}
}
