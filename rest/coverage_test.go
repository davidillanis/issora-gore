package rest

import (
	"bufio"
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestPaginationBoundaryPaths(t *testing.T) {
	if _, err := ParsePageRequest(url.Values{"size": {"not an integer"}}); err == nil {
		t.Error("accepted an invalid page size")
	}
	if _, err := (PageRequestDTO{Direction: "SIDEWAYS"}).Resolve(nil); err == nil {
		t.Error("accepted an invalid direction")
	}
	if _, err := (PageResponseDTO[int]{Size: 2, TotalPages: 1}).MarshalJSON(); err == nil {
		t.Error("accepted inconsistent totalPages")
	}
}

func TestBlankAndEmptySupportedMediaTypes(t *testing.T) {
	if isBlank("\u00a0") || !isBlank(" ") {
		t.Error("unexpected whitespace classification")
	}
	rec := httptest.NewRecorder()
	(Transport{}).Handle(func(http.ResponseWriter, *http.Request) error {
		return UnsupportedMediaType()
	}).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", nil))
	if rec.Code != http.StatusUnsupportedMediaType || !strings.Contains(rec.Body.String(), `"errors":[]`) {
		t.Errorf("response = %d %s", rec.Code, rec.Body.String())
	}
}

func TestStateWriterUnwrapPaths(t *testing.T) {
	rec := httptest.NewRecorder()
	state := &responseStateWriter{ResponseWriter: rec}
	if state.Unwrap() != rec {
		t.Error("plain writer did not unwrap to its original writer")
	}
	wrapped := controllerWriter{ResponseWriter: rec, trackedHijack: trackedHijack{state}}
	if wrapped.Unwrap() != rec {
		t.Error("controller writer did not unwrap to its original writer")
	}
}

type capabilityWriter struct{ *httptest.ResponseRecorder }

func (w *capabilityWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) { return nil, nil, nil }
func (w *capabilityWriter) Push(string, *http.PushOptions) error         { return nil }

func TestStateWriterCapabilityCombinations(t *testing.T) {
	full := &capabilityWriter{httptest.NewRecorder()}
	flusher := http.Flusher(full)
	hijacker := http.Hijacker(full)
	pusher := http.Pusher(full)
	for _, tc := range []struct {
		name   string
		writer http.ResponseWriter
		flush  bool
		hijack bool
		push   bool
	}{
		{"none", struct{ http.ResponseWriter }{full}, false, false, false},
		{"flush", struct {
			http.ResponseWriter
			http.Flusher
		}{full, flusher}, true, false, false},
		{"hijack", struct {
			http.ResponseWriter
			http.Hijacker
		}{full, hijacker}, false, true, false},
		{"push", struct {
			http.ResponseWriter
			http.Pusher
		}{full, pusher}, false, false, true},
		{"flush+hijack", struct {
			http.ResponseWriter
			http.Flusher
			http.Hijacker
		}{full, flusher, hijacker}, true, true, false},
		{"flush+push", struct {
			http.ResponseWriter
			http.Flusher
			http.Pusher
		}{full, flusher, pusher}, true, false, true},
		{"hijack+push", struct {
			http.ResponseWriter
			http.Hijacker
			http.Pusher
		}{full, hijacker, pusher}, false, true, true},
		{"all", full, true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := (&responseStateWriter{ResponseWriter: tc.writer}).withCapabilities()
			_, flush := state.(http.Flusher)
			_, hijack := state.(http.Hijacker)
			_, push := state.(http.Pusher)
			if flush != tc.flush || hijack != tc.hijack || push != tc.push {
				t.Errorf("capabilities: flush=%t, hijack=%t, push=%t", flush, hijack, push)
			}
		})
	}
}

func TestCommittedErrorUsesDefaultLogger(t *testing.T) {
	rec := httptest.NewRecorder()
	(Transport{}).Handle(func(w http.ResponseWriter, _ *http.Request) error {
		w.WriteHeader(http.StatusAccepted)
		return errors.New("after commit")
	}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusAccepted || rec.Body.Len() != 0 {
		t.Errorf("committed response changed: %d %q", rec.Code, rec.Body.String())
	}
}

type errorOnWrite struct{ *httptest.ResponseRecorder }

func (w errorOnWrite) Write([]byte) (int, error) { return 0, errors.New("connection closed") }

func TestWriteFailureUsesDefaultLogger(t *testing.T) {
	rec := httptest.NewRecorder()
	if err := Create(errorOnWrite{rec}, httptest.NewRequest(http.MethodPost, "/", nil), Validation{}, func(context.Context) (int, error) {
		return 1, nil
	}, nil); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusCreated {
		t.Errorf("status = %d", rec.Code)
	}
}

func TestWrapMuxPreservesUnmatchedPathRedirect(t *testing.T) {
	mux := http.NewServeMux()
	req := httptest.NewRequest(http.MethodGet, "//unknown", nil)
	bare := httptest.NewRecorder()
	mux.ServeHTTP(bare, req)
	wrapped := httptest.NewRecorder()
	(Transport{}).WrapMux(mux).ServeHTTP(wrapped, req)
	if bare.Code != http.StatusTemporaryRedirect || wrapped.Code != bare.Code ||
		wrapped.Header().Get("Location") != bare.Header().Get("Location") ||
		wrapped.Body.String() != bare.Body.String() {
		t.Errorf("redirect mismatch: bare=%d %q %q, wrapped=%d %q %q",
			bare.Code, bare.Header().Get("Location"), bare.Body.String(),
			wrapped.Code, wrapped.Header().Get("Location"), wrapped.Body.String())
	}
}
