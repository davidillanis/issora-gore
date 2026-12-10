package util_test

import (
	"errors"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/davidillanis/issora-gore/util"
)

func TestParseFields(t *testing.T) {
	for _, tc := range []struct {
		input   string
		ignored []string
		want    []string
		err     error
	}{
		{" name, ,email,, ", nil, []string{"name", "email"}, nil},
		{"name,name", nil, []string{"name", "name"}, nil},
		{",name,", nil, []string{"name"}, nil},
		{"name,, email, ", []string{" email "}, []string{"name"}, nil},
		{"name, , ", []string{"name"}, nil, util.ErrNoFields},
		{"", nil, nil, util.ErrEmptyFields},
		{" , , ", nil, nil, util.ErrEmptyFields},
		{",,,", nil, nil, util.ErrEmptyFields},
		{"\u2003,\u00a0,name", []string{"Name"}, []string{"\u00a0", "name"}, nil},
	} {
		got, err := util.ParseFields(tc.input, tc.ignored...)
		if !slices.Equal(got, tc.want) || !errors.Is(err, tc.err) {
			t.Errorf("ParseFields(%q, %q) = %q, %v; want %q, %v", tc.input, tc.ignored, got, err, tc.want, tc.err)
		}
	}
}

func TestPeruClock(t *testing.T) {
	// 2026-12-08T02:30:45.123Z at ZoneId.of("America/Lima").
	instant := time.Date(2026, 12, 8, 2, 30, 45, 123_000_000, time.UTC)
	now, err := util.PeruClock(func() time.Time { return instant })
	if err != nil {
		t.Fatal(err)
	}
	got := now()
	if got.Location().String() != "America/Lima" || !got.Equal(instant) ||
		got.Format(time.RFC3339Nano) != "2026-12-07T21:30:45.123-05:00" {
		t.Errorf("Lima time = %v (%v)", got, got.Location())
	}
}

func TestPolygonBoundaries(t *testing.T) {
	square := []util.Coordinate{{Latitude: 0, Longitude: 0}, {Latitude: 0, Longitude: 2}, {Latitude: 2, Longitude: 2}, {Latitude: 2, Longitude: 0}, {Latitude: 0, Longitude: 0}}
	for _, tc := range []struct {
		point  util.Coordinate
		inside bool
	}{
		{util.Coordinate{Latitude: 1, Longitude: 1}, true},
		{util.Coordinate{Latitude: 0, Longitude: 1}, true},
		{util.Coordinate{Latitude: 2, Longitude: 1}, true},
		{util.Coordinate{Latitude: 1, Longitude: 0}, true},
		{util.Coordinate{Latitude: 1, Longitude: 2}, true},
		{square[0], true}, {square[1], true}, {square[2], true}, {square[3], true},
		{util.Coordinate{Latitude: -1, Longitude: 1}, false},
		{util.Coordinate{Latitude: 3, Longitude: 1}, false},
		{util.Coordinate{Latitude: 1, Longitude: math.Nextafter(2, math.Inf(1))}, false},
		{util.Coordinate{Latitude: 1, Longitude: math.Nextafter(2, math.Inf(-1))}, true},
	} {
		if got := util.IsPointInside(tc.point, square); got != tc.inside {
			t.Errorf("%+v inside = %t, want %t", tc.point, got, tc.inside)
		}
	}
	if util.IsPointInside(square[0], square[:2]) {
		t.Error("two vertices do not form a polygon")
	}
	// A repeated vertex makes a zero-length edge; only that vertex is on it.
	degenerate := []util.Coordinate{{0, 0}, {0, 0}, {0, 2}, {2, 2}, {2, 0}}
	if !util.IsPointInside(util.Coordinate{0, 0}, degenerate) ||
		util.IsPointInside(util.Coordinate{-1, 0}, degenerate) {
		t.Error("incorrect classification of a degenerate edge")
	}
}

func TestOfficialZones(t *testing.T) {
	for _, tc := range []struct {
		point                    util.Coordinate
		andahuaylas, sanJeronimo bool
	}{
		{util.Coordinate{Latitude: -13.634, Longitude: -73.350}, true, true},
		{util.Coordinate{Latitude: -13.637, Longitude: -73.355}, true, false},
		{util.Coordinate{Latitude: -13.638, Longitude: -73.341}, false, true},
		{util.Coordinate{}, false, false},
	} {
		if a, s := util.IsPointInsideAndahuaylas(tc.point), util.IsPointInsideSanJeronimo(tc.point); a != tc.andahuaylas || s != tc.sanJeronimo {
			t.Errorf("wrong zone membership for %+v: %t, %t", tc.point, a, s)
		}
	}
}

func TestHaversineAntipodal(t *testing.T) {
	a := util.Coordinate{Latitude: -49.17091865018985, Longitude: -89.51106945598238}
	b := util.Coordinate{Latitude: 49.17091865018985, Longitude: 90.48893054401762}
	want := 6371 * math.Pi
	if got := util.HaversineKM(a, b); math.IsNaN(got) || math.Abs(got-want) > 0.001 {
		t.Errorf("antipodal distance = %g km, want %g km", got, want)
	}
}

func TestDistances(t *testing.T) {
	a, b := util.Coordinate{}, util.Coordinate{Longitude: 1}
	if got := util.HaversineKM(a, b); math.Abs(got-111.19492664455873) > 1e-12 {
		t.Errorf("haversine = %.15f km", got)
	}
	for _, tc := range []struct{ distance, maximum, want float64 }{
		{5, 0, 0.5}, {5, -10, 0.5}, {0, 10, 1}, {5, 10, 0.5}, {20, 10, 0}, {-1, 10, 1},
	} {
		if got, err := util.DistanceScore(tc.distance, tc.maximum); err != nil || got != tc.want {
			t.Errorf("score(%g, %g) = %g, %v; want %g", tc.distance, tc.maximum, got, err, tc.want)
		}
	}
	for _, invalid := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		if _, err := util.DistanceScore(invalid, 10); err == nil {
			t.Errorf("accepted distance %v", invalid)
		}
		if _, err := util.DistanceScore(5, invalid); err == nil {
			t.Errorf("accepted maximum %v", invalid)
		}
	}
}

func TestIsPointInsideNearDiagonalEdge(t *testing.T) {
	polygon := []util.Coordinate{
		{Latitude: 2.8, Longitude: 3},
		{Latitude: 4.1, Longitude: 2.4},
		{Latitude: 0, Longitude: 2.7},
	}
	for _, tc := range []struct {
		name     string
		latitude float64
		inside   bool
	}{
		{"midpoint", 3.45, true},
		{"inside", 3.45 - 1e-8, true},
		{"within edge tolerance", 3.45 + 1e-11, true},
		{"outside", 3.45 + 1e-8, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			point := util.Coordinate{Latitude: tc.latitude, Longitude: 2.7}
			if got := util.IsPointInside(point, polygon); got != tc.inside {
				t.Errorf("IsPointInside(%v) = %t, want %t", point, got, tc.inside)
			}
		})
	}
}
