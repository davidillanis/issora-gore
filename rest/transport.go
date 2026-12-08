package rest

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
)

// Transport handles errors outside REST actions. Applications opt in by using
// Handle for their route handlers and WrapMux for routing errors.
type Transport struct {
	Logger *slog.Logger
}

// Handle adapts a handler that returns errors before committing a response.
func (t Transport) Handle(handler func(http.ResponseWriter, *http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		err := handler(w, r)
		if err == nil {
			return
		}
		var input *requestError
		switch {
		case errors.As(err, &input):
			if input.status == http.StatusUnsupportedMediaType && len(input.mediaTypes) > 0 {
				types := strings.Join(input.mediaTypes, ", ")
				w.Header().Set("Accept", types)
				if r.Method == http.MethodPatch {
					w.Header().Set("Accept-Patch", types)
				}
			}
			writeResponse(w, input.status, input.body)
		default:
			if public := asPublicError(err); public != nil {
				writeResponse(w, public.status, response{Message: public.message, Code: public.code, Errors: public.details})
				return
			}
			writeInternalFailure(w, r, t.Logger, "Unhandled HTTP request failure", err)
		}
	}
}

// WrapMux formats router-generated 404 and 405 errors. Routes registered with
// the mux retain their own responses, including errors written by those routes.
func (t Transport) WrapMux(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
			writeResponse(w, result.status, response{Message: notFoundMessage, Errors: []string{}})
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
			methods = declaredMethods(methods, strings.HasPrefix(headPattern, "GET "))
			writeResponse(w, result.status, response{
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
