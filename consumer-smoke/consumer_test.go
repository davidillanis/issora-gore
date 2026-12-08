package consumer_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/davidillanis/issora-core/rest"
	"github.com/davidillanis/issora-core/util"
)

type product struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

func public(status int, message string, details []string, code string) *rest.PublicError {
	err, configErr := rest.NewPublicError(status, message, details, &code)
	if configErr != nil {
		panic(configErr)
	}
	return err
}

func routes() http.Handler {
	products := []product{{17, "tea"}, {22, "coffee"}, {30, "jam"}}
	invalidFields := public(400, "Invalid fields", []string{"Fix name.", "Fix email."}, "INVALID_FIELDS")
	invalidPage := public(400, "Invalid pagination",
		[]string{"Sort by id or name and use an offset of at most 20."}, "INVALID_PAGINATION")
	policy := rest.PagePolicy{AllowedSortFields: map[string]struct{}{"id": {}, "name": {}}, MaxOffset: 20}
	const validationCode = "INVALID_PRODUCT"
	transport := rest.Transport{}
	mux := http.NewServeMux()
	mux.Handle("GET /resources/{id}", rest.Lookup(func(_ context.Context, id string) (any, bool, error) {
		switch id {
		case "17":
			return map[string]int{"id": 17}, true, nil
		case "invalid-fields":
			return nil, false, invalidFields
		case "unexpected":
			return nil, false, errors.New("private database diagnostic")
		default:
			return nil, false, nil
		}
	}, nil))
	mux.Handle("GET /legacy/resources/{id}", rest.LegacyLookup(func(_ context.Context, id string) (any, bool, error) {
		switch id {
		case "17":
			return map[string]int{"id": 17}, true, nil
		case "optional":
			return nil, true, nil
		default:
			return nil, false, nil
		}
	}, nil))

	find := func(prefix string) []product {
		items := []product{}
		for _, p := range products {
			if strings.HasPrefix(p.Name, prefix) {
				items = append(items, p)
			}
		}
		return items
	}
	mux.HandleFunc("GET /catalog", func(w http.ResponseWriter, r *http.Request) {
		rest.GetAll(w, r, func(context.Context) ([]product, error) {
			return find(r.URL.Query().Get("prefix")), nil
		}, nil)
	})
	mux.HandleFunc("GET /legacy/catalog", func(w http.ResponseWriter, r *http.Request) {
		rest.LegacyList(w, r, find(r.URL.Query().Get("prefix")), nil)
	})
	mux.Handle("POST /catalog", transport.Handle(func(w http.ResponseWriter, r *http.Request) error {
		var input struct{ Name, Category string }
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			return rest.InvalidRequestBody()
		}
		code := validationCode
		validation := rest.Validation{Code: &code}
		if strings.TrimSpace(input.Name) == "" {
			validation.Details = append(validation.Details, "name: Required.")
		}
		if input.Category == "restricted" {
			validation.Details = append(validation.Details, "productRequest: Category is restricted.")
		}
		return rest.Create(w, r, validation, func(context.Context) (product, error) {
			return product{31, input.Name}, nil
		}, nil)
	}))
	mux.Handle("GET /catalog/page", transport.Handle(func(w http.ResponseWriter, r *http.Request) error {
		return rest.Execute(w, r, http.StatusOK, rest.Validation{}, func(context.Context) (rest.Page[product], error) {
			request, err := rest.ParsePageRequest(r.URL.Query())
			if err != nil {
				return rest.Page[product]{}, invalidPage
			}
			page, err := request.Resolve(&policy)
			if err != nil {
				return rest.Page[product]{}, invalidPage
			}
			total := int64(len(products))
			start := min(page.Offset, total)
			end := min(start+page.Size, total)
			return rest.NewPage(page, products[start:end], total), nil
		}, nil)
	}))
	mux.Handle("POST /mvc/input", transport.Handle(func(w http.ResponseWriter, r *http.Request) error {
		var input struct{ Name string }
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			return rest.InvalidRequestBody()
		}
		return nil
	}))
	mux.HandleFunc("GET /mvc/parameter", func(w http.ResponseWriter, r *http.Request) {})
	return transport.WrapMux(mux)
}

type exchange struct {
	Input struct {
		Method string
		Path   string
		Body   string
	}
	Status      int
	ContentType string
	Allow       string
	Body        string
}

func TestConsumerOverHTTP(t *testing.T) {
	handler := routes()
	// Try the TCP listener explicitly so restricted sandboxes can still run the
	// cross-language request checks through the same ServeMux.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		if os.Getenv("ISSORA_REQUIRE_TCP") == "1" {
			t.Fatalf("loopback listener unavailable: %v", err)
		}
		t.Skipf("loopback listener unavailable: %v", err)
	}
	server := &httptest.Server{Listener: listener, Config: &http.Server{Handler: handler}}
	server.Start()
	defer server.Close()
	result, err := server.Client().Get(server.URL + "/resources/17")
	if err != nil {
		t.Fatal(err)
	}
	defer result.Body.Close()
	checkExchange(t, result, exchange{
		Status: 200, ContentType: "application/json",
		Body: `{"isSuccess":true,"message":"Successful operation","errors":null,"data":{"id":17}}`,
	})
}

func TestJavaHTTPParity(t *testing.T) {
	fixture := os.Getenv("ISSORA_JAVA_RESPONSES")
	if fixture == "" {
		t.Skip("run verify.sh with a Java IssoraCore checkout to compare actual responses")
	}
	file, err := os.Open(fixture)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var exchanges []exchange
	if err := json.NewDecoder(file).Decode(&exchanges); err != nil {
		t.Fatal(err)
	}
	if len(exchanges) == 0 {
		t.Fatal("no Java exchanges to compare")
	}
	handler := routes()
	for _, want := range exchanges {
		t.Run(fmt.Sprintf("%s_%s_%s", want.Input.Method, want.Input.Path, want.Input.Body), func(t *testing.T) {
			req := httptest.NewRequest(want.Input.Method, want.Input.Path, strings.NewReader(want.Input.Body))
			req.Header.Set("Accept", "application/json")
			if want.Input.Body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, req)
			result := recorder.Result()
			defer result.Body.Close()
			checkExchange(t, result, want)
		})
	}
}

func checkExchange(t *testing.T, result *http.Response, want exchange) {
	t.Helper()
	if result.StatusCode != want.Status {
		t.Errorf("status = %d, want %d", result.StatusCode, want.Status)
	}
	gotMedia, _, _ := mime.ParseMediaType(result.Header.Get("Content-Type"))
	wantMedia, _, _ := mime.ParseMediaType(want.ContentType)
	if gotMedia != wantMedia {
		t.Errorf("media type = %q, want %q", gotMedia, wantMedia)
	}
	if want.Allow != "" {
		got := result.Header.Get("Allow")
		methods := strings.Split(got, ",")
		for _, method := range strings.Split(want.Allow, ",") {
			if !containsMethod(methods, strings.TrimSpace(method)) {
				t.Errorf("Allow = %q, missing Java method %q", got, method)
			}
		}
	}
	data, err := io.ReadAll(result.Body)
	if err != nil {
		t.Fatal(err)
	}
	if want.Body == "" {
		if len(data) != 0 {
			t.Errorf("expected no body, got %s", data)
		}
		return
	}
	if !reflect.DeepEqual(jsonValue(t, string(data)), jsonValue(t, want.Body)) {
		t.Errorf("JSON = %s, want %s", data, want.Body)
	}
}

func containsMethod(methods []string, want string) bool {
	for _, method := range methods {
		if strings.TrimSpace(method) == want {
			return true
		}
	}
	return false
}

func jsonValue(t *testing.T, data string) any {
	t.Helper()
	decoder := json.NewDecoder(strings.NewReader(data))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		t.Fatalf("invalid JSON %q: %v", data, err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		t.Fatalf("unexpected trailing data in %q", data)
	}
	return value
}

func TestConsumerUtilities(t *testing.T) {
	fields, err := util.ParseFields("name, dni, name", "dni")
	if err != nil || !reflect.DeepEqual(fields, []string{"name", "name"}) {
		t.Fatalf("unexpected fields: %v (%v)", fields, err)
	}
}
