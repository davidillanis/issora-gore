package model

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Decimal preserves the JSON numeric representation without converting it to a float.
type Decimal string

var numberPattern = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$`)

func (d Decimal) MarshalJSON() ([]byte, error) {
	if !numberPattern.MatchString(string(d)) {
		return nil, errors.New("invalid decimal")
	}
	return []byte(d), nil
}
func (d *Decimal) UnmarshalJSON(raw []byte) error {
	v := Decimal(raw)
	if _, err := v.MarshalJSON(); err != nil {
		return err
	}
	*d = v
	return nil
}

// Sign compares the coefficient with zero; even very large exponents need no expansion.
func (d Decimal) Sign() (int, error) {
	if !numberPattern.MatchString(string(d)) {
		return 0, errors.New("invalid decimal")
	}
	s := string(d)
	if i := strings.IndexAny(s, "eE"); i >= 0 {
		s = s[:i]
	}
	for _, c := range s {
		if c >= '1' && c <= '9' {
			if s[0] == '-' {
				return -1, nil
			}
			return 1, nil
		}
	}
	return 0, nil
}

// StringSet represents the Java DTO's Set<String> as a JSON array of unique
// values. It preserves the first occurrence of each member and a single null.
type StringSet []*string

func (s StringSet) MarshalJSON() ([]byte, error) {
	return json.Marshal(uniqueStrings(s))
}

func (s *StringSet) UnmarshalJSON(raw []byte) error {
	var values []*string
	if err := json.Unmarshal(raw, &values); err != nil {
		return err
	}
	*s = uniqueStrings(values)
	return nil
}

func uniqueStrings(values []*string) []*string {
	if values == nil {
		return nil
	}
	type key struct {
		value   string
		present bool
	}
	seen := make(map[key]struct{}, len(values))
	result := make([]*string, 0, len(values))
	for _, value := range values {
		var k key
		if value != nil {
			k = key{value: *value, present: true}
		}
		if _, exists := seen[k]; !exists {
			seen[k] = struct{}{}
			result = append(result, value)
		}
	}
	return result
}

type UUID string

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func (u UUID) Valid() bool { return uuidPattern.MatchString(string(u)) }
func (u UUID) MarshalJSON() ([]byte, error) {
	if !u.Valid() {
		return nil, errors.New("invalid UUID")
	}
	return json.Marshal(strings.ToLower(string(u)))
}
func (u *UUID) UnmarshalJSON(raw []byte) error {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return err
	}
	v := UUID(strings.ToLower(s))
	if !v.Valid() {
		return errors.New("invalid UUID")
	}
	*u = v
	return nil
}

type OSType string

const (
	Android OSType = "ANDROID"
	IOS     OSType = "IOS"
	Web     OSType = "WEB"
)

func (o OSType) Valid() bool { return o == Android || o == IOS || o == Web }
func (o OSType) MarshalJSON() ([]byte, error) {
	if !o.Valid() {
		return nil, errors.New("invalid operating system")
	}
	return json.Marshal(string(o))
}
func (o *OSType) UnmarshalJSON(raw []byte) error {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return err
	}
	v := OSType(s)
	if !v.Valid() {
		return errors.New("invalid operating system")
	}
	*o = v
	return nil
}

type LocalDate string
type LocalDateTime string

const dateLayout = "2006-01-02"
const dateTimeLayout = "2006-01-02T15:04:05"

var localTimePattern = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d(:\d\d(\.\d{1,9})?)?$`)

func validDate(s string) bool {
	d, e := time.Parse(dateLayout, s)
	return e == nil && d.Format(dateLayout) == s
}
func canonicalTime(s string) (string, error) {
	if !localTimePattern.MatchString(s) {
		return "", errors.New("invalid local date and time")
	}
	if len(s) == 16 {
		s += ":00"
	}
	t, e := time.Parse(dateTimeLayout, s)
	if e != nil {
		return "", e
	}
	base := t.Format(dateTimeLayout)
	if t.Nanosecond() != 0 {
		base += "." + strings.TrimRight(fmt.Sprintf("%09d", t.Nanosecond()), "0")
	}
	return base, nil
}
func (d LocalDate) MarshalJSON() ([]byte, error) {
	if !validDate(string(d)) {
		return nil, errors.New("invalid local date")
	}
	return json.Marshal(string(d))
}
func (d *LocalDate) UnmarshalJSON(raw []byte) error {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return err
	}
	if !validDate(s) {
		return errors.New("invalid local date")
	}
	*d = LocalDate(s)
	return nil
}
func (d LocalDateTime) MarshalJSON() ([]byte, error) {
	s, e := canonicalTime(string(d))
	if e != nil {
		return nil, e
	}
	return json.Marshal(s)
}
func (d *LocalDateTime) UnmarshalJSON(raw []byte) error {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return err
	}
	v, e := canonicalTime(s)
	if e != nil {
		return e
	}
	*d = LocalDateTime(v)
	return nil
}
