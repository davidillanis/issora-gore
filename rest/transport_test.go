package rest_test

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/davidillanis/issora-gore/rest"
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

func TestTransportNotFound(t *testing.T) {
	for _, err := range []error{rest.ErrNotFound, fmt.Errorf("repository: %w", rest.ErrNotFound)} {
		handler := (rest.Transport{}).Handle(func(http.ResponseWriter, *http.Request) error {
			return err
		})
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/products/42", nil))
		if rec.Code != http.StatusNotFound || rec.Body.String() != `{"isSuccess":false,"message":"Resource not found","errors":["Resource not found"],"data":null}` {
			t.Errorf("error %v: got %d %s", err, rec.Code, rec.Body.String())
		}
	}
}

func TestTransportKeepsCommittedResponse(t *testing.T) {
	for _, tc := range []struct {
		name string
		send func(http.ResponseWriter) error
		code int
		body string
	}{
		{"implicit status", func(w http.ResponseWriter) error {
			_, err := w.Write([]byte(`{"ok":true}`))
			return err
		}, http.StatusOK, `{"ok":true}`},
		{"explicit status", func(w http.ResponseWriter) error {
			w.WriteHeader(http.StatusAccepted)
			return nil
		}, http.StatusAccepted, ""},
		{"flush", func(w http.ResponseWriter) error {
			return http.NewResponseController(w).Flush()
		}, http.StatusOK, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var logs strings.Builder
			transport := rest.Transport{Logger: slog.New(slog.NewTextHandler(&logs, nil))}
			handler := transport.Handle(func(w http.ResponseWriter, r *http.Request) error {
				w.Header().Set("Content-Type", "text/plain")
				if err := tc.send(w); err != nil {
					t.Fatal(err)
				}
				return rest.MissingParameter("id")
			})

			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
			if recorder.Code != tc.code || recorder.Body.String() != tc.body ||
				recorder.Header().Get("Content-Type") != "text/plain" {
				t.Errorf("response changed after commit: %d %q %q", recorder.Code, recorder.Body.String(), recorder.Header())
			}
			if !strings.Contains(logs.String(), "HTTP handler failed after starting the response") {
				t.Errorf("missing post-commit error log: %s", logs.String())
			}
		})
	}
}

func TestTransportReplacesPreparedContentLength(t *testing.T) {
	handler := (rest.Transport{}).Handle(func(w http.ResponseWriter, _ *http.Request) error {
		w.Header().Set("Content-Length", "1")
		return rest.InvalidRequestBody()
	})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", nil))

	checkOperation(t, rec, http.StatusBadRequest, `{"isSuccess":false,"message":"Bad request","errors":["Invalid request body"],"data":null}`)
	if got := rec.Result().Header.Get("Content-Length"); got != "" {
		t.Errorf("unexpected Content-Length %q", got)
	}
}

func TestWrapMuxPreservesAsteriskTarget(t *testing.T) {
	mux := http.NewServeMux()
	bare := httptest.NewRecorder()
	mux.ServeHTTP(bare, httptest.NewRequest(http.MethodOptions, "*", nil))

	wrapped := httptest.NewRecorder()
	(rest.Transport{}).WrapMux(mux).ServeHTTP(wrapped, httptest.NewRequest(http.MethodOptions, "*", nil))
	if wrapped.Code != bare.Code || wrapped.Body.String() != bare.Body.String() ||
		wrapped.Header().Get("Connection") != bare.Header().Get("Connection") ||
		wrapped.Header().Get("Location") != bare.Header().Get("Location") {
		t.Errorf("wrapped mux: %d %v %q, bare mux: %d %v %q",
			wrapped.Code, wrapped.Header(), wrapped.Body.String(), bare.Code, bare.Header(), bare.Body.String())
	}
}

type optionalResponseWriter struct {
	*httptest.ResponseRecorder
	hijacked bool
	pushed   string
}

func (w *optionalResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	w.hijacked = true
	return nil, nil, nil
}

func (w *optionalResponseWriter) Push(target string, _ *http.PushOptions) error {
	w.pushed = target
	return nil
}

func TestTransportPreservesWriterCapabilities(t *testing.T) {
	rec := httptest.NewRecorder()
	plain := struct{ http.ResponseWriter }{rec}
	optional := &optionalResponseWriter{ResponseRecorder: httptest.NewRecorder()}

	for _, original := range []http.ResponseWriter{plain, rec, optional} {
		handler := (rest.Transport{}).Handle(func(w http.ResponseWriter, _ *http.Request) error {
			flusher, flush := w.(http.Flusher)
			hijacker, hijack := w.(http.Hijacker)
			pusher, push := w.(http.Pusher)
			_, wantFlush := original.(http.Flusher)
			_, wantHijack := original.(http.Hijacker)
			_, wantPush := original.(http.Pusher)
			if flush != wantFlush || hijack != wantHijack || push != wantPush {
				t.Fatalf("%T: got Flush=%t Hijack=%t Push=%t, want %t %t %t",
					original, flush, hijack, push, wantFlush, wantHijack, wantPush)
			}
			if push {
				if err := pusher.Push("/asset", nil); err != nil {
					t.Fatal(err)
				}
			}
			if flush {
				flusher.Flush()
			}
			if hijack {
				if _, _, err := hijacker.Hijack(); err != nil {
					t.Fatal(err)
				}
			}
			return nil
		})
		handler.ServeHTTP(original, httptest.NewRequest("GET", "/", nil))
	}
	if !rec.Flushed || !optional.Flushed || !optional.hijacked || optional.pushed != "/asset" {
		t.Fatal("optional calls did not reach the underlying writer")
	}
}

func TestTransportAllowedMethodsWithTab(t *testing.T) {
	probe := http.NewServeMux()
	probe.HandleFunc("GET\t/items", func(http.ResponseWriter, *http.Request) {})
	_, pattern := probe.Handler(httptest.NewRequest(http.MethodGet, "/items", nil))
	if pattern == "" {
		t.Skip("this Go version does not recognize tab-separated ServeMux method patterns")
	}
	for _, explicitHead := range []bool{false, true} {
		mux := http.NewServeMux()
		mux.HandleFunc("GET\t/items", func(http.ResponseWriter, *http.Request) {})
		detail := "GET"
		if explicitHead {
			mux.HandleFunc("HEAD\t/items", func(http.ResponseWriter, *http.Request) {})
			detail = "GET, HEAD"
		}
		rec := httptest.NewRecorder()
		(rest.Transport{}).WrapMux(mux).ServeHTTP(rec, httptest.NewRequest("POST", "/items", nil))
		if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "GET, HEAD" {
			t.Fatalf("got status %d and Allow %q", rec.Code, rec.Header().Get("Allow"))
		}
		assertJSON(t, rec.Body.String(), fmt.Sprintf(`{"isSuccess":false,"message":"Method not allowed","errors":["Allowed methods: %s"],"data":null}`, detail))
	}
}

type unwrappingResponseWriter struct{ http.ResponseWriter }

func (w unwrappingResponseWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func TestTransportTracksControllerHijackThroughMiddleware(t *testing.T) {
	rec := &optionalResponseWriter{ResponseRecorder: httptest.NewRecorder()}
	var log strings.Builder
	transport := rest.Transport{Logger: slog.New(slog.NewTextHandler(&log, nil))}
	handler := transport.Handle(func(w http.ResponseWriter, _ *http.Request) error {
		if _, ok := w.(http.Hijacker); ok {
			t.Fatal("middleware writer does not expose Hijacker directly")
		}
		if _, _, err := http.NewResponseController(w).Hijack(); err != nil {
			t.Fatal(err)
		}
		return errors.New("after hijack")
	})
	handler.ServeHTTP(unwrappingResponseWriter{rec}, httptest.NewRequest("GET", "/", nil))
	if !rec.hijacked || rec.Body.Len() != 0 || !strings.Contains(log.String(), "after hijack") {
		t.Fatalf("hijacked=%t, body=%q, log=%q", rec.hijacked, rec.Body.String(), log.String())
	}
}
