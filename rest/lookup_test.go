package rest_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/davidillanis/issora-core/rest"
)

// The first ten cases mirror the modern route in Java's RestContractSmokeTest.
func TestLookupContract(t *testing.T) {
	type resource struct {
		ID int `json:"id"`
	}
	code := "INVALID_FIELDS"
	invalid, err := rest.NewPublicError(400, "Invalid fields", []string{"Fix name.", "Fix email."}, &code)
	if err != nil {
		t.Fatal(err)
	}
	restricted, err := rest.NewPublicError(403, "This resource is restricted.", []string{}, nil)
	if err != nil {
		t.Fatal(err)
	}

	const absent = `{"isSuccess":false,"message":"Resource not found","errors":["Resource not found"],"data":null}`
	const failure = `{"isSuccess":false,"message":"Internal server error","errors":["An error has occurred"],"data":null}`
	cases := []struct {
		id         string
		value      any
		found      bool
		err        error
		status     int
		body       string
		diagnostic string
	}{
		{id: "17", value: resource{17}, found: true, status: 200,
			body: `{"isSuccess":true,"message":"Successful operation","errors":null,"data":{"id":17}}`},
		{id: "absent", status: 404, body: absent},
		{id: "known-missing", err: fmt.Errorf("private missing diagnostic: %w", rest.ErrNotFound), status: 404, body: absent},
		{id: "public-missing", err: rest.NotFoundWithDetail("Check the resource number."), status: 404,
			body: `{"isSuccess":false,"message":"Resource not found","errors":["Check the resource number."],"data":null}`},
		{id: "conflict", err: rest.Conflict("The resource is already closed."), status: 409,
			body: `{"isSuccess":false,"message":"Conflict","errors":["The resource is already closed."],"data":null}`},
		{id: "invalid-fields", err: fmt.Errorf("private validation context: %w", invalid), status: 400,
			body: `{"isSuccess":false,"message":"Invalid fields","code":"INVALID_FIELDS","errors":["Fix name.","Fix email."],"data":null}`},
		{id: "restricted", err: restricted, status: 403,
			body: `{"isSuccess":false,"message":"This resource is restricted.","errors":[],"data":null}`},
		{id: "unexpected", err: errors.New("private database diagnostic"), status: 500, body: failure,
			diagnostic: "private database diagnostic"},
		{id: "null-result", value: (*resource)(nil), found: true, status: 500, body: failure,
			diagnostic: "REST lookup returned null for a found resource"},
		{id: "spring-error", err: errors.New("private Spring diagnostic"), status: 500, body: failure,
			diagnostic: "private Spring diagnostic"},
		{id: "invalid-json", value: make(chan int), found: true, status: 500, body: failure,
			diagnostic: "encode lookup result"},
		{id: "blank-conflict", err: rest.Conflict(" "), status: 409,
			body: `{"isSuccess":false,"message":"Conflict","errors":["Conflict"],"data":null}`},
	}

	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			var logs bytes.Buffer
			logger := slog.New(slog.NewTextHandler(&logs, nil))
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			calls := 0
			mux := http.NewServeMux()
			mux.Handle("GET /resources/{id}", rest.Lookup(func(gotCtx context.Context, id string) (any, bool, error) {
				calls++
				if id != tc.id || gotCtx != ctx {
					t.Errorf("resolver received ID %q or a different context", id)
				}
				return tc.value, tc.found, tc.err
			}, logger))

			req := httptest.NewRequest(http.MethodGet, "/resources/"+tc.id, nil).WithContext(ctx)
			req.Header.Set("Accept", "application/json")
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if calls != 1 {
				t.Errorf("resolver called %d times, want 1", calls)
			}
			if rec.Code != tc.status {
				t.Errorf("HTTP status = %d, want %d", rec.Code, tc.status)
			}
			mediaType, _, err := mime.ParseMediaType(rec.Header().Get("Content-Type"))
			if err != nil || mediaType != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", rec.Header().Get("Content-Type"))
			}
			assertJSON(t, rec.Body.String(), tc.body)
			if tc.diagnostic != "" {
				if !strings.Contains(logs.String(), "REST lookup failed") || !strings.Contains(logs.String(), tc.diagnostic) {
					t.Errorf("missing diagnostic in logs: %q", logs.String())
				}
				if strings.Contains(rec.Body.String(), tc.diagnostic) {
					t.Error("diagnostic leaked in response")
				}
			}
		})
	}
}

func assertJSON(t *testing.T, got, want string) {
	t.Helper()
	var actual, expected any
	if err := json.Unmarshal([]byte(got), &actual); err != nil {
		t.Fatalf("invalid response JSON: %v", err)
	}
	if err := json.Unmarshal([]byte(want), &expected); err != nil {
		t.Fatalf("invalid expected JSON: %v", err)
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Errorf("response = %s, want %s", got, want)
	}
}

func TestPublicErrorValidation(t *testing.T) {
	empty, blank := "", " "
	for _, tc := range []struct {
		name    string
		status  int
		message string
		details []string
		code    *string
	}{
		{"non-4xx", 500, "message", []string{}, nil},
		{"blank message", 400, " ", []string{}, nil},
		{"nil details", 400, "message", nil, nil},
		{"blank detail", 400, "message", []string{" "}, nil},
		{"blank code", 400, "message", []string{}, &blank},
		{"empty code", 400, "message", []string{}, &empty},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := rest.NewPublicError(tc.status, tc.message, tc.details, tc.code); err == nil {
				t.Error("expected invalid public error to be rejected")
			}
		})
	}
}

func TestPublicErrorCopiesDetails(t *testing.T) {
	details := []string{"original"}
	public, err := rest.NewPublicError(400, "message", details, nil)
	if err != nil {
		t.Fatal(err)
	}
	details[0] = "changed"

	mux := http.NewServeMux()
	mux.Handle("GET /resources/{id}", rest.Lookup(func(context.Context, string) (string, bool, error) {
		return "", false, public
	}, nil))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/resources/17", nil))
	assertJSON(t, rec.Body.String(), `{"isSuccess":false,"message":"message","errors":["original"],"data":null}`)
}
