package rest_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/davidillanis/issora-gore/rest"
)

const internalFailure = `{"isSuccess":false,"message":"Internal server error","errors":["An error has occurred"],"data":null}`

func TestCatalogContract(t *testing.T) {
	type product struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	}
	validationCode, conflictCode := "INVALID_PRODUCT", "PRODUCT_EXISTS"
	conflict, err := rest.NewPublicError(409, "Product exists", []string{"Choose another name."}, &conflictCode)
	if err != nil {
		t.Fatal(err)
	}
	restricted, err := rest.NewPublicError(403, "Catalog is restricted", []string{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	failure := errors.New("private catalog diagnostic")

	cases := []struct {
		name, method, target, input string
		status, calls               int
		body                        string
	}{
		{"create", "POST", "/catalog", `{"name":"bread","category":"food"}`, 201, 1,
			`{"isSuccess":true,"message":"Successful operation","errors":null,"data":{"id":31,"name":"bread"}}`},
		{"field", "POST", "/catalog", `{"name":" ","category":"food"}`, 400, 0,
			`{"isSuccess":false,"message":"Validation failed","code":"INVALID_PRODUCT","errors":["name: Required."],"data":null}`},
		{"object", "POST", "/catalog", `{"name":"bread","category":"restricted"}`, 400, 0,
			`{"isSuccess":false,"message":"Validation failed","code":"INVALID_PRODUCT","errors":["productRequest: Category is restricted."],"data":null}`},
		{"mixed", "POST", "/catalog", `{"name":" ","category":"restricted"}`, 400, 0,
			`{"isSuccess":false,"message":"Validation failed","code":"INVALID_PRODUCT","errors":["name: Required.","productRequest: Category is restricted."],"data":null}`},
		{"conflict", "POST", "/catalog", `{"name":"tea"}`, 409, 1,
			`{"isSuccess":false,"message":"Product exists","code":"PRODUCT_EXISTS","errors":["Choose another name."],"data":null}`},
		{"create failure", "POST", "/catalog", `{"name":"failure"}`, 500, 1, internalFailure},
		{"list", "GET", "/catalog?prefix=t", "", 200, 1,
			`{"isSuccess":true,"message":"Successful operation","errors":null,"data":[{"id":17,"name":"tea"}]}`},
		{"empty list", "GET", "/catalog?prefix=absent", "", 200, 1,
			`{"isSuccess":true,"message":"Successful operation","errors":null,"data":[]}`},
		{"restricted list", "GET", "/catalog?prefix=restricted", "", 403, 1,
			`{"isSuccess":false,"message":"Catalog is restricted","errors":[],"data":null}`},
		{"list failure", "GET", "/catalog?prefix=failure", "", 500, 1, internalFailure},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var logs strings.Builder
			logger := slog.New(slog.NewTextHandler(&logs, nil))
			calls := 0
			mux := http.NewServeMux()
			mux.HandleFunc("POST /catalog", func(w http.ResponseWriter, r *http.Request) {
				var input struct{ Name, Category string }
				if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
					t.Fatal(err)
				}
				validation := rest.Validation{Code: &validationCode}
				if strings.TrimSpace(input.Name) == "" {
					validation.Details = append(validation.Details, "name: Required.")
				}
				if input.Category == "restricted" {
					validation.Details = append(validation.Details, "productRequest: Category is restricted.")
				}
				err := rest.Create(w, r, validation, func(ctx context.Context) (product, error) {
					calls++
					if ctx != r.Context() {
						t.Error("action received a different request context")
					}
					switch input.Name {
					case "tea":
						return product{}, conflict
					case "failure":
						return product{}, failure
					default:
						return product{31, input.Name}, nil
					}
				}, logger)
				if err != nil {
					t.Fatal(err)
				}
			})
			mux.HandleFunc("GET /catalog", func(w http.ResponseWriter, r *http.Request) {
				rest.GetAll(w, r, func(context.Context) ([]product, error) {
					calls++
					switch r.URL.Query().Get("prefix") {
					case "t":
						return []product{{17, "tea"}}, nil
					case "restricted":
						return nil, restricted
					case "failure":
						return nil, failure
					default:
						return []product{}, nil
					}
				}, logger)
			})
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.target, strings.NewReader(tc.input)))
			checkOperation(t, rec, tc.status, tc.body)
			if calls != tc.calls {
				t.Errorf("calls = %d, want %d", calls, tc.calls)
			}
			if tc.status == 500 && !strings.Contains(logs.String(), failure.Error()) {
				t.Errorf("missing diagnostic in log: %q", logs.String())
			}
		})
	}
}

func TestExecuteContract(t *testing.T) {
	code := "INVALID_PRODUCT"
	details := []string{"name: Required.", "product: Unsupported combination."}
	cases := []struct {
		name       string
		validation rest.Validation
		value      any
		err        error
		status     int
		calls      int
		body       string
	}{
		{"accepted", rest.Validation{Code: &code}, "queued", nil, 202, 1,
			`{"isSuccess":true,"message":"Successful operation","errors":null,"data":"queued"}`},
		{"null result", rest.Validation{}, (*string)(nil), nil, 202, 1,
			`{"isSuccess":true,"message":"Successful operation","errors":null,"data":null}`},
		{"invalid with code", rest.Validation{Code: &code, Details: details}, nil, nil, 400, 0,
			`{"isSuccess":false,"message":"Validation failed","code":"INVALID_PRODUCT","errors":["name: Required.","product: Unsupported combination."],"data":null}`},
		{"invalid without code", rest.Validation{Details: details}, nil, nil, 400, 0,
			`{"isSuccess":false,"message":"Validation failed","errors":["name: Required.","product: Unsupported combination."],"data":null}`},
		{"missing parameter", rest.Validation{}, nil, fmt.Errorf("parse input: %w", rest.MissingParameter("id")), 400, 1,
			`{"isSuccess":false,"message":"Bad request","errors":["Required parameter: id"],"data":null}`},
		{"missing", rest.Validation{}, nil, rest.ErrNotFound, 404, 1,
			`{"isSuccess":false,"message":"Resource not found","errors":["Resource not found"],"data":null}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/actions", nil)
			calls := 0
			err := rest.Execute(rec, req, 202, tc.validation, func(context.Context) (any, error) {
				calls++
				return tc.value, tc.err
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

func TestOperationConfiguration(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	action := func(context.Context) (int, error) {
		t.Fatal("invalid configuration ran action")
		return 0, nil
	}
	for _, status := range []int{0, 199, 204, 205, 300, 301, 400, 500} {
		if err := rest.Execute(rec, req, status, rest.Validation{}, action, nil); err == nil {
			t.Errorf("accepted invalid success status %d", status)
		}
	}
	for _, code := range []string{"", " "} {
		validation := rest.Validation{Code: &code, Details: []string{"name: Required."}}
		if err := rest.Create(rec, req, validation, action, nil); err == nil {
			t.Errorf("Create accepted invalid validation code %q", code)
		}
		if err := rest.Execute(rec, req, 200, validation, action, nil); err == nil {
			t.Errorf("Execute accepted invalid validation code %q", code)
		}
	}
	if rec.Body.Len() != 0 || len(rec.Header()) != 0 {
		t.Error("invalid configuration wrote an HTTP response")
	}
}

func TestCreateAndGetAllNullResults(t *testing.T) {
	var logs strings.Builder
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	req := httptest.NewRequest(http.MethodPost, "/catalog", nil)
	rec := httptest.NewRecorder()
	err := rest.Create(rec, req, rest.Validation{}, func(context.Context) (*string, error) {
		return nil, nil
	}, logger)
	if err != nil {
		t.Fatal(err)
	}
	checkOperation(t, rec, 500, internalFailure)

	rec = httptest.NewRecorder()
	rest.GetAll(rec, req, func(context.Context) ([]string, error) {
		return nil, nil
	}, logger)
	checkOperation(t, rec, 200, `{"isSuccess":true,"message":"Successful operation","errors":null,"data":[]}`)
	if !strings.Contains(logs.String(), "REST creation returned null") {
		t.Errorf("missing creation diagnostic in %q", logs.String())
	}
}

func TestGetAllEncodesBytesAsListElements(t *testing.T) {
	rec := httptest.NewRecorder()
	rest.GetAll(rec, httptest.NewRequest(http.MethodGet, "/catalog", nil), func(context.Context) ([]byte, error) {
		return []byte{1, 2}, nil
	}, nil)
	checkOperation(t, rec, 200, `{"isSuccess":true,"message":"Successful operation","errors":null,"data":[1,2]}`)
}

func checkOperation(t *testing.T, rec *httptest.ResponseRecorder, status int, body string) {
	t.Helper()
	if rec.Code != status {
		t.Errorf("status = %d, want %d", rec.Code, status)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	assertJSON(t, rec.Body.String(), body)
}

type failingResponseWriter struct {
	*httptest.ResponseRecorder
	writes int
}

func (w *failingResponseWriter) Write([]byte) (int, error) {
	w.writes++
	return 0, errors.New("connection closed")
}

func TestResponseWriteFailureIsLogged(t *testing.T) {
	var log strings.Builder
	logger := slog.New(slog.NewTextHandler(&log, nil))
	w := &failingResponseWriter{ResponseRecorder: httptest.NewRecorder()}
	r := httptest.NewRequest(http.MethodPost, "/products", nil)

	err := rest.Create(w, r, rest.Validation{}, func(context.Context) (string, error) {
		return "bread", nil
	}, logger)
	if err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusCreated || w.writes != 1 {
		t.Fatalf("status = %d, body writes = %d, want 201 and one write", w.Code, w.writes)
	}
	for _, want := range []string{"REST response write failed", "status=201", "connection closed"} {
		if !strings.Contains(log.String(), want) {
			t.Errorf("log = %q, want it to contain %q", log.String(), want)
		}
	}
}
