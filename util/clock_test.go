package util

import (
	"errors"
	"testing"
	"time"
)

func TestPeruClockDefaultAndLocationFailure(t *testing.T) {
	clock, err := PeruClock(nil)
	if err != nil || clock().Location().String() != PeruZone {
		t.Fatalf("default clock error = %v", err)
	}

	original := loadPeruLocation
	t.Cleanup(func() { loadPeruLocation = original })
	unavailable := errors.New("zone data unavailable")
	loadPeruLocation = func(name string) (*time.Location, error) {
		if name != PeruZone {
			t.Errorf("loaded %q, want %q", name, PeruZone)
		}
		return nil, unavailable
	}
	got, err := PeruClock(nil)
	if got != nil || !errors.Is(err, unavailable) {
		t.Fatalf("clock is nil = %t, error = %v; want unavailable", got == nil, err)
	}
}
