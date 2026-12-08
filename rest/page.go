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

// PageRequestDTO contains pagination inputs before defaults and policy are applied.
type PageRequestDTO struct {
	Page      int64
	Size      int64
	SortBy    string
	Direction SortDirection
}

// PageRequest is the original name of PageRequestDTO.
type PageRequest = PageRequestDTO

// ParsePageQuery reads pagination from the raw URL query, rejecting malformed
// encoding before it can silently discard parameters.
func ParsePageQuery(rawQuery string) (PageRequestDTO, error) {
	query, err := url.ParseQuery(rawQuery)
	if err != nil {
		return PageRequestDTO{}, InvalidParameter("query", "")
	}
	return ParsePageRequest(query)
}

// ParsePageRequest reads the REST query parameters. Page and size accept the
// signed 32-bit range used by the Java HTTP contract. Omitted values use defaults
// when Resolve is called. Repeated pagination parameters are invalid.
// For HTTP requests, use ParsePageQuery with r.URL.RawQuery. URL.Query silently
// discards malformed parameters before this function can see them.
func ParsePageRequest(query url.Values) (PageRequestDTO, error) {
	for _, key := range [...]string{"page", "size", "sortBy", "direction"} {
		if len(query[key]) > 1 {
			return PageRequestDTO{}, InvalidRequest([]string{"Repeated parameter: " + key})
		}
	}
	page, err := parsePageNumber(query, "page")
	if err != nil {
		return PageRequestDTO{}, err
	}
	size, err := parsePageNumber(query, "size")
	if err != nil {
		return PageRequestDTO{}, err
	}
	rawDirection := query.Get("direction")
	direction := SortDirection(strings.TrimSpace(rawDirection))
	if rawDirection != "" && direction != Ascending && direction != Descending {
		return PageRequestDTO{}, InvalidParameter("direction", "ASC or DESC")
	}
	return PageRequestDTO{Page: page, Size: size, SortBy: query.Get("sortBy"), Direction: direction}, nil
}

func parsePageNumber(query url.Values, key string) (int64, error) {
	raw := query.Get(key)
	if raw == "" {
		return 0, nil
	}
	number, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 32)
	if err != nil {
		return 0, InvalidParameter(key, "Integer")
	}
	return number, nil
}

// PagePolicy restricts offset and sorting for one endpoint. MaxOffset is
// inclusive. A nil or empty allowlist permits requests without sorting.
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
// repository query. Use a policy for public endpoints. A nil policy allows any
// representable offset and sort field.
func (request PageRequestDTO) Resolve(policy *PagePolicy) (ResolvedPage, error) {
	page := max(0, request.Page)
	size := request.Size
	if size < 1 || size > 100 {
		size = 10
	}
	if page > math.MaxInt64/size {
		return ResolvedPage{}, InvalidParameter("page", "")
	}
	offset := page * size
	sortBy := request.SortBy
	if isBlank(sortBy) {
		sortBy = ""
	}
	if policy != nil {
		if policy.MaxOffset < 0 {
			return ResolvedPage{}, errors.New("pagination policy requires a non-negative maximum offset")
		}
		if offset > policy.MaxOffset {
			return ResolvedPage{}, InvalidRequest([]string{fmt.Sprintf("Page offset must be at most %d.", policy.MaxOffset)})
		}
		if _, allowed := policy.AllowedSortFields[sortBy]; sortBy != "" && !allowed {
			return ResolvedPage{}, InvalidParameter("sortBy", "allowed sort field")
		}
	}

	result := ResolvedPage{Page: page, Size: size, Offset: offset, SortBy: sortBy}
	switch request.Direction {
	case "", Ascending:
		result.Direction = Ascending
	case Descending:
		result.Direction = Descending
	default:
		return ResolvedPage{}, InvalidParameter("direction", "ASC or DESC")
	}
	return result, nil
}

// PageResponseDTO is the payload returned in data by a paginated REST endpoint.
type PageResponseDTO[T any] struct {
	Content       []T   `json:"content"`
	Page          int64 `json:"page"`
	Size          int64 `json:"size"`
	TotalElements int64 `json:"totalElements"`
	TotalPages    int64 `json:"totalPages"`
}

// NewPageResponseDTO combines the results for a resolved page with the repository's total
// for the full query. An empty result preserves the requested page metadata.
func NewPageResponseDTO[T any](request ResolvedPage, content []T, totalElements int64) PageResponseDTO[T] {
	return PageResponseDTO[T]{
		Content:       content,
		Page:          request.Page,
		Size:          request.Size,
		TotalElements: totalElements,
		TotalPages:    pageCount(request.Size, totalElements),
	}
}

func pageCount(size, total int64) int64 {
	if size <= 0 || total <= 0 {
		return 0
	}
	return 1 + (total-1)/size
}

// MarshalJSON rejects inconsistent pagination metadata and represents empty content as [].
func (page PageResponseDTO[T]) MarshalJSON() ([]byte, error) {
	if page.Page < 0 || page.Size < 0 || page.TotalElements < 0 || page.Size == 0 && page.TotalElements > 0 {
		return nil, errors.New("invalid page metadata")
	}
	if page.TotalPages != pageCount(page.Size, page.TotalElements) {
		return nil, errors.New("page totalPages does not match size and totalElements")
	}
	count := int64(len(page.Content))
	if count > 0 && (count > page.Size || count > page.TotalElements || page.Page > (page.TotalElements-count)/page.Size) {
		return nil, errors.New("page content exceeds the available results")
	}

	type metadata PageResponseDTO[T]
	content := page.Content
	if content == nil {
		content = []T{}
	}
	return json.Marshal(struct {
		Content any `json:"content"`
		metadata
	}{jsonList(content), metadata(page)})
}

// Page preserves the original response type for existing consumers.
type Page[T any] PageResponseDTO[T]

// NewPage builds a response using the original Page type.
func NewPage[T any](request ResolvedPage, content []T, totalElements int64) Page[T] {
	return Page[T](NewPageResponseDTO(request, content, totalElements))
}

// MarshalJSON uses the same wire format as PageResponseDTO.
func (page Page[T]) MarshalJSON() ([]byte, error) {
	return PageResponseDTO[T](page).MarshalJSON()
}
