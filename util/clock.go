package util

import (
	"time"
	_ "time/tzdata" // Keep Lima's zone data available on minimal installations.
)

const PeruZone = "America/Lima"

// PeruClock returns a clock that reports instants in America/Lima. Pass nil
// to use the system clock or supply a fixed time source for tests.
func PeruClock(source func() time.Time) (func() time.Time, error) {
	location, err := time.LoadLocation(PeruZone)
	if err != nil {
		return nil, err
	}
	if source == nil {
		source = time.Now
	}
	return func() time.Time { return source().In(location) }, nil
}
