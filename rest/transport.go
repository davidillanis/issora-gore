package rest

import (
	"bufio"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"
)

// Transport handles errors outside REST actions. Applications opt in by using
// Handle for their route handlers and WrapMux for routing errors.
type Transport struct {
	Logger *slog.Logger
}

// Handle adapts a handler that returns errors. After the response starts,
// a returned error is logged because the HTTP response can no longer change.
func (t Transport) Handle(handler func(http.ResponseWriter, *http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writer := &responseStateWriter{ResponseWriter: w}
		if err := handler(writer.withCapabilities(), r); err != nil {
			if writer.committed {
				logger := t.Logger
				if logger == nil {
					logger = slog.Default()
				}
				logger.ErrorContext(r.Context(), "HTTP handler failed after starting the response", "error", err)
				return
			}
			writeFailure(writer, r, t.Logger, "Unhandled HTTP request failure", err)
		}
	}
}

type responseStateWriter struct {
	http.ResponseWriter
	committed bool
}

func (w *responseStateWriter) Unwrap() http.ResponseWriter {
	// A controller can find Hijack through a middleware's Unwrap even when
	// that middleware does not itself implement http.Hijacker. Keep tracking
	// the takeover without exposing Hijacker directly on the handler's writer.
	if _, wraps := w.ResponseWriter.(interface{ Unwrap() http.ResponseWriter }); wraps {
		return controllerWriter{w.ResponseWriter, trackedHijack{w}}
	}
	return w.ResponseWriter
}

type controllerWriter struct {
	http.ResponseWriter
	trackedHijack
}

func (w controllerWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *responseStateWriter) WriteHeader(status int) {
	if status >= 200 || status == http.StatusSwitchingProtocols {
		w.committed = true
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *responseStateWriter) Write(body []byte) (int, error) {
	w.committed = true
	return w.ResponseWriter.Write(body)
}

type trackedFlush struct{ writer *responseStateWriter }

func (f trackedFlush) Flush() { _ = f.writer.FlushError() }

func (w *responseStateWriter) FlushError() error {
	err := http.NewResponseController(w.ResponseWriter).Flush()
	if !errors.Is(err, http.ErrNotSupported) {
		w.committed = true
	}
	return err
}

type trackedHijack struct{ writer *responseStateWriter }

func (h trackedHijack) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	w := h.writer
	conn, rw, err := http.NewResponseController(w.ResponseWriter).Hijack()
	if err == nil {
		w.committed = true
	}
	return conn, rw, err
}

// Each returned writer exposes only the optional interfaces available on the
// underlying writer. The embedded state writer still handles all HTTP writes.
func (w *responseStateWriter) withCapabilities() http.ResponseWriter {
	_, flush := w.ResponseWriter.(http.Flusher)
	_, hijack := w.ResponseWriter.(http.Hijacker)
	pusher, push := w.ResponseWriter.(http.Pusher)
	f := trackedFlush{w}
	h := trackedHijack{w}
	switch {
	case flush && hijack && push:
		return struct {
			*responseStateWriter
			http.Flusher
			http.Hijacker
			http.Pusher
		}{w, f, h, pusher}
	case flush && hijack:
		return struct {
			*responseStateWriter
			http.Flusher
			http.Hijacker
		}{w, f, h}
	case flush && push:
		return struct {
			*responseStateWriter
			http.Flusher
			http.Pusher
		}{w, f, pusher}
	case hijack && push:
		return struct {
			*responseStateWriter
			http.Hijacker
			http.Pusher
		}{w, h, pusher}
	case flush:
		return struct {
			*responseStateWriter
			http.Flusher
		}{w, f}
	case hijack:
		return struct {
			*responseStateWriter
			http.Hijacker
		}{w, h}
	case push:
		return struct {
			*responseStateWriter
			http.Pusher
		}{w, pusher}
	default:
		return w
	}
}

// WrapMux formats router-generated 404 and 405 errors. Routes registered with
// the mux retain their own responses, including errors written by those routes.
func (t Transport) WrapMux(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.RequestURI == "*" {
			mux.ServeHTTP(w, r)
			return
		}
		handler, pattern := mux.Handler(r)
		if pattern != "" {
			mux.ServeHTTP(w, r)
			return
		}

		// ServeMux uses an empty pattern for its generated 404 and 405 handlers.
		// Capture their status and headers without committing the plain-text body.
		result := &routeErrorWriter{header: make(http.Header)}
		handler.ServeHTTP(result, r)
		switch result.status {
		case http.StatusNotFound:
			writeResponse(w, r, t.Logger, result.status, response{Message: notFoundMessage, Errors: []string{}})
		case http.StatusMethodNotAllowed:
			allow := result.header.Get("Allow")
			if allow != "" {
				w.Header().Set("Allow", allow)
			}
			methods := strings.Split(allow, ", ")
			// ServeMux adds implicit HEAD support to GET. The Java detail lists
			// declared methods, while the HTTP header reflects the Go router.
			head := r.Clone(r.Context())
			head.Method = http.MethodHead
			_, headPattern := mux.Handler(head)
			separator := strings.IndexAny(headPattern, " \t")
			implicitHead := separator >= 0 && headPattern[:separator] == http.MethodGet
			methods = declaredMethods(methods, implicitHead)
			writeResponse(w, r, t.Logger, result.status, response{
				Message: "Method not allowed",
				Errors:  describeList("Allowed methods: ", methods),
			})
		default:
			handler.ServeHTTP(w, r)
		}
	})
}

type routeErrorWriter struct {
	header http.Header
	status int
}

func (w *routeErrorWriter) Header() http.Header            { return w.header }
func (w *routeErrorWriter) WriteHeader(status int)         { w.status = status }
func (w *routeErrorWriter) Write(body []byte) (int, error) { return len(body), nil }

func declaredMethods(methods []string, implicitHead bool) []string {
	declared := make([]string, 0, len(methods))
	for _, method := range methods {
		if method == "" || method == http.MethodHead && implicitHead {
			continue
		}
		declared = append(declared, method)
	}
	return declared
}

type requestError struct {
	status     int
	body       response
	mediaTypes []string
}

func (err *requestError) Error() string { return err.body.Message }

// InvalidRequestBody reports an unreadable request body.
func InvalidRequestBody() error { return badRequest("Invalid request body") }

// MissingParameter reports the name of a required parameter.
func MissingParameter(name string) error { return badRequest("Required parameter: " + name) }

// InvalidParameter reports a parameter name and an optional public type label.
func InvalidParameter(name, expectedType string) error {
	detail := "Invalid parameter: " + name
	if expectedType != "" {
		detail += " (expected " + expectedType + ")"
	}
	return badRequest(detail)
}

func badRequest(detail string) error {
	return &requestError{status: http.StatusBadRequest, body: response{
		Message: "Bad request", Errors: []string{detail},
	}}
}

// InvalidRequest reports ordered field or method validation errors.
func InvalidRequest(details []string) error {
	return &requestError{status: http.StatusBadRequest, body: response{
		Message: "Validation failed", Errors: append([]string{}, details...),
	}}
}

// UnsupportedMediaType reports the media types accepted by the route.
func UnsupportedMediaType(supported ...string) error {
	return &requestError{
		status: http.StatusUnsupportedMediaType,
		body: response{
			Message: "Unsupported media type",
			Errors:  describeList("Supported media types: ", supported),
		},
		mediaTypes: append([]string(nil), supported...),
	}
}

func describeList(prefix string, values []string) []string {
	if len(values) == 0 {
		return []string{}
	}
	return []string{prefix + strings.Join(values, ", ")}
}
