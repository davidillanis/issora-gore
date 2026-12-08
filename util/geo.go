package util

import (
	"errors"
	"math"
)

// Coordinate is a point in decimal degrees.
type Coordinate struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// IsPointInside tests a polygon, including points exactly on edges and vertices.
func IsPointInside(point Coordinate, polygon []Coordinate) bool {
	if len(polygon) < 3 {
		return false
	}
	inside := false
	previous := polygon[len(polygon)-1]
	for _, vertex := range polygon {
		if onSegment(point, vertex, previous) {
			return true
		}
		if (vertex.Longitude > point.Longitude) != (previous.Longitude > point.Longitude) &&
			point.Latitude < (previous.Latitude-vertex.Latitude)*(point.Longitude-vertex.Longitude)/(previous.Longitude-vertex.Longitude)+vertex.Latitude {
			inside = !inside
		}
		previous = vertex
	}
	return inside
}

func onSegment(p, a, b Coordinate) bool {
	if a == b || p == a || p == b {
		return p == a || p == b
	}
	return (p.Latitude-a.Latitude)*(b.Longitude-a.Longitude) == (p.Longitude-a.Longitude)*(b.Latitude-a.Latitude) &&
		p.Latitude >= min(a.Latitude, b.Latitude) && p.Latitude <= max(a.Latitude, b.Latitude) &&
		p.Longitude >= min(a.Longitude, b.Longitude) && p.Longitude <= max(a.Longitude, b.Longitude)
}

// IsPointInsideAndahuaylas checks the official Andahuaylas polygon.
func IsPointInsideAndahuaylas(point Coordinate) bool {
	return IsPointInside(point, andahuaylas[:])
}

// IsPointInsideSanJeronimo checks the official San Jerónimo polygon.
func IsPointInsideSanJeronimo(point Coordinate) bool {
	return IsPointInside(point, sanJeronimo[:])
}

// HaversineKM returns the great-circle distance in kilometers with radius 6371 km.
func HaversineKM(a, b Coordinate) float64 {
	const radians = math.Pi / 180
	lat := math.Sin((b.Latitude - a.Latitude) * radians / 2)
	lon := math.Sin((b.Longitude - a.Longitude) * radians / 2)
	h := lat*lat + math.Cos(a.Latitude*radians)*math.Cos(b.Latitude*radians)*lon*lon
	return 2 * 6371 * math.Asin(math.Sqrt(h))
}

// DistanceScore returns a score in [0,1] or 0.5 for a nonpositive maximum.
func DistanceScore(distanceKM, maxKM float64) (float64, error) {
	if math.IsNaN(distanceKM) || math.IsInf(distanceKM, 0) || math.IsNaN(maxKM) || math.IsInf(maxKM, 0) {
		return 0, errors.New("Distances must be finite")
	}
	if maxKM <= 0 {
		return 0.5, nil
	}
	return min(1, max(0, 1-distanceKM/maxKM)), nil
}
