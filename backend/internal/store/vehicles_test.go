package store

import (
	"math"
	"testing"
)

func TestBearingDegrees(t *testing.T) {
	tests := []struct {
		name      string
		latitude  float64
		longitude float64
		want      float64
	}{
		{name: "north", latitude: 30.1, longitude: 104, want: 0},
		{name: "east", latitude: 30, longitude: 104.1, want: 90},
		{name: "south", latitude: 29.9, longitude: 104, want: 180},
		{name: "west", latitude: 30, longitude: 103.9, want: 270},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := bearingDegrees(30, 104, test.latitude, test.longitude)
			if math.Abs(got-test.want) > 0.5 {
				t.Fatalf("bearingDegrees() = %v, want %v", got, test.want)
			}
		})
	}
}
