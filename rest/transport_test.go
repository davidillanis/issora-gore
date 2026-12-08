package rest_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/davidillanis/issora-core/rest"
)

func TestTransportContract(t *testing.T) {
	const validation = `{"isSuccess":false,"message":"Validation failed","errors":[%q],"data":null}`
	const badRequest = `{"isSuccess":false,"message":"Bad request","errors":[%q],"data":null}`
	code := "DELIVERED"
	public, err := rest.NewPublicError(409, "No se puede cancelar", []string{"El pedido ya fue entregado."}, &code)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, method, target, contentType, input string
		status                                   int
		body                                     string
	}{
		{"field", "POST", "/mvc/input", "application/json", `{"name":""}`, 400,
			fmt.Sprintf(validation, "name: Required.")},
		{"body", "POST", "/mvc/input", "application/json", "{private diagnostics", 400,
			fmt.Sprintf(badRequest, "Invalid request body")},
		{"missing query", "GET", "/mvc/parameter", "", "", 400,
			fmt.Sprintf(badRequest, "Required parameter: query")},
		{"invalid query", "GET", "/mvc/parameter?query=ok&page=private-value", "", "", 400,
			fmt.Sprintf(badRequest, "Invalid parameter: page (expected Integer)")},
		{"method validation", "GET", "/mvc/parameter?query=ok&page=0", "", "", 400,
			fmt.Sprintf(validation, "page: Must be positive.")},
		{"method", "POST", "/mvc/parameter", "", "", 405,
			`{"isSuccess":false,"message":"Method not allowed","errors":["Allowed methods: GET"],"data":null}`},
		{"media type", "POST", "/mvc/input", "text/plain", "private-value", 415,
			`{"isSuccess":false,"message":"Unsupported media type","errors":["Supported media types: application/json, application/*+json"],"data":null}`},
		{"missing route", "GET", "/mvc/not-found", "", "", 404,
			`{"isSuccess":false,"message":"Resource not found","errors":[],"data":null}`},
		{"public", "GET", "/mvc/public", "", "", 409,
			`{"isSuccess":false,"message":"No se puede cancelar","code":"DELIVERED","errors":["El pedido ya fue entregado."],"data":null}`},
		{"unexpected", "GET", "/mvc/unexpected", "", "", 500, internalFailure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var logs strings.Builder
			transport := rest.Transport{Logger: slog.New(slog.NewTextHandler(&logs, nil))}
			mux := http.NewServeMux()
			mux.Handle("POST /mvc/input", transport.Handle(func(w http.ResponseWriter, r *http.Request) error {
				mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
				if err != nil || (mediaType != "application/json" && !strings.HasSuffix(mediaType, "+json")) {
					return rest.UnsupportedMediaType("application/json", "application/*+json")
				}
				var input struct{ Name string }
				if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
					return rest.InvalidRequestBody()
				}
				if strings.TrimSpace(input.Name) == "" {
					return rest.InvalidRequest([]string{"name: Required."})
				}
				return nil
			}))
			mux.Handle("GET /mvc/parameter", transport.Handle(func(w http.ResponseWriter, r *http.Request) error {
				query := r.URL.Query()
				if !query.Has("query") {
					return rest.MissingParameter("query")
				}
				if raw := query.Get("page"); raw != "" {
					page, err := strconv.Atoi(raw)
					if err != nil {
						return rest.InvalidParameter("page", "Integer")
					}
					if page < 1 {
						return rest.InvalidRequest([]string{"page: Must be positive."})
					}
				}
				return nil
			}))
			mux.Handle("GET /mvc/public", transport.Handle(func(http.ResponseWriter, *http.Request) error {
				return public
			}))
			mux.Handle("GET /mvc/unexpected", transport.Handle(func(http.ResponseWriter, *http.Request) error {
				return errors.New("private diagnostic")
			}))

			rec := httptest.NewRecorder()
			req := httptest.NewRequest(tc.method, tc.target, strings.NewReader(tc.input))
			req.Header.Set("Content-Type", tc.contentType)
			transport.WrapMux(mux).ServeHTTP(rec, req)
			checkOperation(t, rec, tc.status, tc.body)
			switch tc.status {
			case http.StatusMethodNotAllowed:
				if got := rec.Header().Get("Allow"); got != "GET, HEAD" {
					t.Errorf("Allow = %q, want the router's GET, HEAD", got)
				}
			case http.StatusUnsupportedMediaType:
				if got := rec.Header().Get("Accept"); got != "application/json, application/*+json" {
					t.Errorf("Accept = %q", got)
				}
			case http.StatusInternalServerError:
				if !strings.Contains(logs.String(), "private diagnostic") {
					t.Errorf("missing diagnostic in log: %q", logs.String())
				}
			}
		})
	}
}

func TestTransportOptInAndRouterDelegation(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /input", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "invalid input", http.StatusBadRequest)
	})
	mux.HandleFunc("GET /own/{id}", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, r.PathValue("id"), http.StatusNotFound)
	})
	mux.HandleFunc("GET /tree/", func(http.ResponseWriter, *http.Request) {})
	mux.HandleFunc("HEAD /own/{id}", func(http.ResponseWriter, *http.Request) {})
	transport := (rest.Transport{}).WrapMux(mux)
	redirect := httptest.NewRecorder()
	mux.ServeHTTP(redirect, httptest.NewRequest("GET", "/tree", nil))

	for _, tc := range []struct {
		handler        http.Handler
		method, target string
		status         int
		body           string
	}{
		{mux, "POST", "/input", 400, "invalid input\n"},
		{mux, "GET", "/outside", 404, "404 page not found\n"},
		{mux, "POST", "/own/a", 405, "Method Not Allowed\n"},
		{transport, "GET", "/own/a", 404, "a\n"},
		{transport, "GET", "/tree", redirect.Code, redirect.Body.String()},
		{transport, "POST", "/own/a", 405, ""},
	} {
		rec := httptest.NewRecorder()
		tc.handler.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.target, nil))
		if rec.Code != tc.status || tc.body != "" && rec.Body.String() != tc.body {
			t.Errorf("%s %s: status %d, body %q", tc.method, tc.target, rec.Code, rec.Body.String())
		}
		if tc.target == "/tree" && rec.Header().Get("Location") != "/tree/" {
			t.Errorf("redirect lost Location: %v", rec.Header())
		}
		if tc.status == 405 && tc.body == "" {
			assertJSON(t, rec.Body.String(), `{"isSuccess":false,"message":"Method not allowed","errors":["Allowed methods: GET, HEAD"],"data":null}`)
		}
	}
}

func TestTransportUnsupportedPatchMediaType(t *testing.T) {
	handler := (rest.Transport{}).Handle(func(w http.ResponseWriter, _ *http.Request) error {
		w.Header().Set("Vary", "Content-Type")
		return rest.UnsupportedMediaType("application/json")
	})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/input", nil))
	checkOperation(t, rec, 415,
		`{"isSuccess":false,"message":"Unsupported media type","errors":["Supported media types: application/json"],"data":null}`)
	for _, header := range []string{"Accept", "Accept-Patch"} {
		if got := rec.Header().Get(header); got != "application/json" {
			t.Errorf("%s = %q, want application/json", header, got)
		}
	}
	if got := rec.Header().Get("Vary"); got != "Content-Type" {
		t.Errorf("Vary = %q, want Content-Type", got)
	}
}
