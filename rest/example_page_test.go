package rest_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/davidillanis/issora-gore/rest"
)

func ExampleExecute_pagination() {
	type product struct {
		ID int `json:"id"`
	}

	policy := rest.PagePolicy{
		AllowedSortFields: map[string]struct{}{"id": {}},
		MaxOffset:         100,
	}
	queries := 0
	query := func(_ context.Context, page rest.ResolvedPage) ([]product, int64, error) {
		queries++
		if page.Offset >= 1 {
			return nil, 1, nil
		}
		return []product{{ID: 17}}, 1, nil
	}

	transport := rest.Transport{}
	handler := transport.Handle(func(w http.ResponseWriter, r *http.Request) error {
		request, err := rest.ParsePageQuery(r.URL.RawQuery)
		if err != nil {
			return err
		}

		page, err := request.Resolve(&policy)
		if err != nil {
			return err
		}

		return rest.Execute(w, r, http.StatusOK, rest.Validation{}, func(ctx context.Context) (rest.PageResponseDTO[product], error) {
			items, total, err := query(ctx, page)
			if err != nil {
				return rest.PageResponseDTO[product]{}, err
			}
			return rest.NewPageResponseDTO(page, items, total), nil
		}, nil)
	})

	for _, path := range []string{"/products?page=abc", "/products?page=%ZZ", "/products?page=1&page=2", "/products?sortBy=name", "/products"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		fmt.Println(response.Code, response.Body.String())
	}
	fmt.Println("Queries:", queries)

	// Output:
	// 400 {"isSuccess":false,"message":"Bad request","errors":["Invalid parameter: page (expected Integer)"],"data":null}
	// 400 {"isSuccess":false,"message":"Bad request","errors":["Invalid parameter: query"],"data":null}
	// 400 {"isSuccess":false,"message":"Validation failed","errors":["Repeated parameter: page"],"data":null}
	// 400 {"isSuccess":false,"message":"Bad request","errors":["Invalid parameter: sortBy (expected allowed sort field)"],"data":null}
	// 200 {"isSuccess":true,"message":"Successful operation","errors":null,"data":{"content":[{"id":17}],"page":0,"size":10,"totalElements":1,"totalPages":1}}
	// Queries: 1
}
