package rest

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
)

// SortDirection is the direction of a requested sort.
type SortDirection string

const (
	Ascending  SortDirection = "ASC"
	Descending SortDirection = "DESC"
)

// PageRequest contains pagination inputs before defaults and policy are applied.
type PageRequest struct {
	Page      int64
	Size      int64
	SortBy    string
	Direction SortDirection
}

// ParsePageRequest reads the REST query parameters. Page and size accept the
// signed 32-bit range used by the Java HTTP contract. Omitted values use defaults
// when Resolve is called. The caller chooses how to expose parsing errors.
func ParsePageRequest(query url.Values) (PageRequest, error) {
	page, err := parsePageNumber(query, "page")
	if err != nil {
		return PageRequest{}, err
	}
	size, err := parsePageNumber(query, "size")
	if err != nil {
		return PageRequest{}, err
	}
	rawDirection := query.Get("direction")
	direction := SortDirection(strings.TrimSpace(rawDirection))
	if rawDirection != "" && direction != Ascending && direction != Descending {
		return PageRequest{}, errors.New("invalid pagination direction")
	}
	return PageRequest{Page: page, Size: size, SortBy: query.Get("sortBy"), Direction: direction}, nil
}

func parsePageNumber(query url.Values, key string) (int64, error) {
	raw := query.Get(key)
	if raw == "" {
		return 0, nil
	}
	number, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 32)
	if err != nil {
		return 0, fmt.Errorf("invalid pagination parameter %s: %w", key, err)
	}
	return number, nil
}

// PagePolicy restricts offset and sorting for one endpoint. MaxOffset is
// inclusive. An empty allowlist permits requests without sorting.
type PagePolicy struct {
	AllowedSortFields map[string]struct{}
	MaxOffset         int64
}

// ResolvedPage contains the effective inputs for a repository query.
// An empty SortBy means the request provides no sort.
type ResolvedPage struct {
	Page      int64
	Size      int64
	Offset    int64
	SortBy    string
	Direction SortDirection
}

// Resolve applies defaults and checks the offset before it can be used in a
// repository query. A nil policy allows any representable offset and sort field.
func (request PageRequest) Resolve(policy *PagePolicy) (ResolvedPage, error) {
	page := max(0, request.Page)
	size := request.Size
	if size < 1 || size > 100 {
		size = 10
	}
	if page > math.MaxInt64/size {
		return ResolvedPage{}, errors.New("page offset overflows int64")
	}
	offset := page * size
	sortBy := request.SortBy
	if isBlank(sortBy) {
		sortBy = ""
	}
	if policy != nil {
		if policy.AllowedSortFields == nil || policy.MaxOffset < 0 {
			return ResolvedPage{}, errors.New("pagination policy requires a sort allowlist and a non-negative maximum offset")
		}
		if offset > policy.MaxOffset {
			return ResolvedPage{}, errors.New("page offset exceeds the maximum allowed")
		}
		if _, allowed := policy.AllowedSortFields[sortBy]; sortBy != "" && !allowed {
			return ResolvedPage{}, fmt.Errorf("sort field is not allowed: %q", sortBy)
		}
	}

	result := ResolvedPage{Page: page, Size: size, Offset: offset, SortBy: sortBy}
	switch request.Direction {
	case "", Ascending:
		result.Direction = Ascending
	case Descending:
		result.Direction = Descending
	default:
		return ResolvedPage{}, errors.New("invalid pagination direction")
	}
	return result, nil
}

// Page is the payload returned in data by a paginated REST endpoint.
type Page[T any] struct {
	Content       []T   `json:"content"`
	Page          int64 `json:"page"`
	Size          int64 `json:"size"`
	TotalElements int64 `json:"totalElements"`
	TotalPages    int64 `json:"totalPages"`
}

// NewPage combines the results for a resolved page with the repository's total
// for the full query. An empty result preserves the requested page metadata.
func NewPage[T any](request ResolvedPage, content []T, totalElements int64) Page[T] {
	var totalPages int64
	if request.Size > 0 && totalElements > 0 {
		totalPages = 1 + (totalElements-1)/request.Size
	}
	return Page[T]{
		Content:       content,
		Page:          request.Page,
		Size:          request.Size,
		TotalElements: totalElements,
		TotalPages:    totalPages,
	}
}

// MarshalJSON represents empty content as [] even when the repository returned nil.
func (page Page[T]) MarshalJSON() ([]byte, error) {
	type metadata Page[T]
	content := page.Content
	if content == nil {
		content = []T{}
	}
	return json.Marshal(struct {
		Content any `json:"content"`
		metadata
	}{jsonList(content), metadata(page)})
}
