package rest_test

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"sort"
	"testing"

	"github.com/davidillanis/issora-gore/rest"
)

func TestCatalogPaginationContract(t *testing.T) {
	type product struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	}
	policy := rest.PagePolicy{AllowedSortFields: map[string]struct{}{"id": {}, "name": {}}, MaxOffset: 20}
	code := "INVALID_PAGINATION"
	invalid, err := rest.NewPublicError(400, "Invalid pagination",
		[]string{"Sort by id or name and use an offset of at most 20."}, &code)
	if err != nil {
		t.Fatal(err)
	}
	const invalidBody = `{"isSuccess":false,"message":"Invalid pagination","code":"INVALID_PAGINATION","errors":["Sort by id or name and use an offset of at most 20."],"data":null}`
	const success = `{"isSuccess":true,"message":"Successful operation","errors":null,"data":%s}`
	firstPage := func(size int) string {
		return fmt.Sprintf(success, fmt.Sprintf(`{"content":[{"id":17,"name":"tea"},{"id":22,"name":"coffee"},{"id":30,"name":"jam"}],"page":0,"size":%d,"totalElements":3,"totalPages":1}`, size))
	}
	for _, tc := range []struct {
		name, query string
		status      int
		body        string
	}{
		{"defaults", "", 200, firstPage(10)},
		{"negative page", "?page=-1", 200, firstPage(10)},
		{"size zero", "?size=0", 200, firstPage(10)},
		{"size above maximum", "?size=101", 200, firstPage(10)},
		{"maximum size", "?size=100", 200, firstPage(100)},
		{"ascending default", "?size=2&sortBy=name", 200, fmt.Sprintf(success,
			`{"content":[{"id":22,"name":"coffee"},{"id":30,"name":"jam"}],"page":0,"size":2,"totalElements":3,"totalPages":2}`)},
		{"descending", "?size=2&sortBy=name&direction=DESC", 200, fmt.Sprintf(success,
			`{"content":[{"id":17,"name":"tea"},{"id":30,"name":"jam"}],"page":0,"size":2,"totalElements":3,"totalPages":2}`)},
		{"empty at inclusive limit", "?page=2", 200, fmt.Sprintf(success,
			`{"content":[],"page":2,"size":10,"totalElements":3,"totalPages":1}`)},
		{"offset beyond limit", "?page=3", 400, invalidBody},
		{"field outside allowlist", "?sortBy=cost", 400, invalidBody},
		{"field must match exactly", "?sortBy=+name+", 400, invalidBody},
		{"blank field", "?sortBy=++", 200, firstPage(10)},
		{"oversized page input", "?page=9223372036854775807&size=100", 400, invalidBody},
		{"invalid direction", "?direction=desc", 400, invalidBody},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			repository := func(page rest.ResolvedPage) rest.Page[product] {
				calls++
				products := []product{{17, "tea"}, {22, "coffee"}, {30, "jam"}}
				if page.SortBy != "" {
					sort.Slice(products, func(i, j int) bool {
						a, b := products[i], products[j]
						if page.Direction == rest.Descending {
							a, b = b, a
						}
						if page.SortBy == "name" {
							return a.Name < b.Name
						}
						return a.ID < b.ID
					})
				}
				total := int64(len(products))
				start := min(page.Offset, total)
				end := min(start+page.Size, total)
				var content []product
				if start < end {
					content = products[start:end]
				}
				return rest.NewPage(page, content, total)
			}
			mux := http.NewServeMux()
			mux.HandleFunc("GET /catalog/page", func(w http.ResponseWriter, r *http.Request) {
				err := rest.Execute(w, r, http.StatusOK, rest.Validation{}, func(context.Context) (rest.Page[product], error) {
					request, err := rest.ParsePageRequest(r.URL.Query())
					if err != nil {
						return rest.Page[product]{}, invalid
					}
					resolved, err := request.Resolve(&policy)
					if err != nil {
						return rest.Page[product]{}, invalid
					}
					return repository(resolved), nil
				}, nil)
				if err != nil {
					t.Fatal(err)
				}
			})
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/catalog/page"+tc.query, nil))
			checkOperation(t, rec, tc.status, tc.body)
			wantCalls := 0
			if tc.status == http.StatusOK {
				wantCalls = 1
			}
			if calls != wantCalls {
				t.Errorf("repository calls = %d, want %d", calls, wantCalls)
			}
		})
	}
}

func TestResolvePageOffset(t *testing.T) {
	noSort := map[string]struct{}{}
	for _, tc := range []struct {
		name    string
		request rest.PageRequest
		policy  *rest.PagePolicy
		want    int64
		wantErr bool
	}{
		{"defaults before offset", rest.PageRequest{Page: 5, Size: 101}, &rest.PagePolicy{AllowedSortFields: noSort, MaxOffset: 50}, 50, false},
		{"limit against effective size", rest.PageRequest{Page: 5, Size: 101}, &rest.PagePolicy{AllowedSortFields: noSort, MaxOffset: 49}, 0, true},
		{"32-bit page with 64-bit offset", rest.PageRequest{Page: math.MaxInt32, Size: 100}, nil, 214_748_364_700, false},
		{"last representable offset", rest.PageRequest{Page: math.MaxInt64, Size: 1}, nil, math.MaxInt64, false},
		{"multiplication overflow", rest.PageRequest{Page: math.MaxInt64, Size: 100}, nil, 0, true},
		{"negative limit", rest.PageRequest{}, &rest.PagePolicy{AllowedSortFields: noSort, MaxOffset: -1}, 0, true},
		{"nil allowlist", rest.PageRequest{}, &rest.PagePolicy{}, 0, false},
		{"nil allowlist rejects sorting", rest.PageRequest{SortBy: "id"}, &rest.PagePolicy{}, 0, true},
		{"nil allowlist enforces offset", rest.PageRequest{Page: 2}, &rest.PagePolicy{MaxOffset: 10}, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.request.Resolve(tc.policy)
			if (err != nil) != tc.wantErr || got.Offset != tc.want {
				t.Errorf("offset = %d, error = %v, want offset %d and error = %t", got.Offset, err, tc.want, tc.wantErr)
			}
		})
	}
}

func TestPageZeroValueAndLargeTotal(t *testing.T) {
	page, err := (rest.PageRequest{Size: 2}).Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	value := rest.NewPage[int](page, nil, math.MaxInt64)
	if value.TotalPages != math.MaxInt64/2+1 {
		t.Errorf("total pages = %d", value.TotalPages)
	}
	rec := httptest.NewRecorder()
	err = rest.Execute(rec, httptest.NewRequest(http.MethodGet, "/page", nil), 200, rest.Validation{}, func(context.Context) (rest.Page[int], error) {
		return rest.Page[int]{}, nil
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	checkOperation(t, rec, 200,
		`{"isSuccess":true,"message":"Successful operation","errors":null,"data":{"content":[],"page":0,"size":0,"totalElements":0,"totalPages":0}}`)
}

func TestPageResolveSort(t *testing.T) {
	request := rest.PageRequest{SortBy: "createdAt", Direction: rest.Descending}
	page, err := request.Resolve(nil)
	want := rest.ResolvedPage{Size: 10, SortBy: "createdAt", Direction: rest.Descending}
	if err != nil || page != want {
		t.Errorf("resolved page = %+v, error = %v, want %+v", page, err, want)
	}
}

func TestExecuteRejectsInconsistentPage(t *testing.T) {
	for _, tc := range []struct {
		name    string
		request rest.ResolvedPage
		content []int
		total   int64
	}{
		{"negative total", rest.ResolvedPage{Size: 2}, nil, -1},
		{"content with zero total", rest.ResolvedPage{Size: 2}, []int{1}, 0},
		{"content longer than total", rest.ResolvedPage{Size: 2}, []int{1, 2}, 1},
		{"content longer than page size", rest.ResolvedPage{Size: 1}, []int{1, 2}, 10},
		{"content beyond remaining results", rest.ResolvedPage{Page: 1, Size: 2}, []int{3, 4}, 3},
		{"offset would overflow", rest.ResolvedPage{Page: math.MaxInt64, Size: 2}, []int{1}, math.MaxInt64},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/page", nil)
			err := rest.Execute(rec, req, http.StatusOK, rest.Validation{}, func(context.Context) (rest.PageResponseDTO[int], error) {
				return rest.NewPageResponseDTO(tc.request, tc.content, tc.total), nil
			}, nil)
			if err != nil {
				t.Fatal(err)
			}
			checkOperation(t, rec, http.StatusInternalServerError, internalFailure)
		})
	}
}
