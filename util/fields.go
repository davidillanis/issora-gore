// Package util contains the shared field, time and geographic utilities.
package util

import (
	"errors"
	"slices"
	"strings"
	"unicode"
)

var (
	ErrEmptyFields = errors.New("El parámetro fields no puede estar vacío")
	ErrNoFields    = errors.New("El parámetro fields no contiene campos permitidos")
)

// ParseFields splits a field selection by commas, discards blank elements and
// preserves order and duplicates. Exclusions match exactly after trimming.
func ParseFields(input string, ignored ...string) ([]string, error) {
	excluded := make([]string, len(ignored))
	for i, field := range ignored {
		excluded[i] = trimField(field)
	}
	var result []string
	hasFields := false
	for _, field := range strings.Split(input, ",") {
		field = trimField(field)
		if strings.IndexFunc(field, func(r rune) bool { return !javaWhitespace(r) }) == -1 {
			continue
		}
		hasFields = true
		if !slices.Contains(excluded, field) {
			result = append(result, field)
		}
	}
	if !hasFields {
		return nil, ErrEmptyFields
	}
	if len(result) == 0 {
		return nil, ErrNoFields
	}
	return result, nil
}

// Java trims code points up to U+0020, then uses isBlank for empty fields.
func trimField(field string) string {
	return strings.TrimFunc(field, func(r rune) bool { return r <= ' ' })
}

func javaWhitespace(r rune) bool {
	switch r {
	case '\u0085', '\u00a0', '\u2007', '\u202f':
		return false
	default:
		return unicode.IsSpace(r) || r >= '\x1c' && r <= '\x1f'
	}
}
