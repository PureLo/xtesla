package httpapi

import (
	"errors"
	"math"
	"net/url"
	"strings"
	"testing"
)

func TestParseAmapPolyline(t *testing.T) {
	boundaries := parseAmapPolyline(
		"104.1,30.6;104.2,30.7;104.3,30.8|103.9,30.5;104.0,30.5;104.0,30.6",
	)

	if len(boundaries) != 2 {
		t.Fatalf("len(boundaries) = %d, want 2", len(boundaries))
	}
	if got := boundaries[0][0]; got != [2]float64{104.1, 30.6} {
		t.Fatalf("first point = %v, want [104.1 30.6]", got)
	}
	if got := boundaries[1][2]; got != [2]float64{104.0, 30.6} {
		t.Fatalf("last point = %v, want [104 30.6]", got)
	}
}

func TestParseAmapPolylineSkipsInvalidRings(t *testing.T) {
	boundaries := parseAmapPolyline("104.1,30.6;104.2,30.7|bad;104.3,30.8;104.4,30.9")

	if len(boundaries) != 0 {
		t.Fatalf("len(boundaries) = %d, want 0", len(boundaries))
	}
}

func TestSimplifyRingReducesDenseCurve(t *testing.T) {
	points := make([][2]float64, 0, 40)
	for index := 0; index < 40; index++ {
		angle := (float64(index) / 39) * (math.Pi / 2)
		points = append(points, [2]float64{
			104 + math.Cos(angle)*0.1,
			30 + math.Sin(angle)*0.1,
		})
	}

	simplified := simplifyRing(points, 0.001)

	if len(simplified) >= len(points) {
		t.Fatalf(
			"len(simplified) = %d, want fewer than %d points",
			len(simplified),
			len(points),
		)
	}
	if len(simplified) < 3 {
		t.Fatalf("len(simplified) = %d, want at least 3", len(simplified))
	}
}

func TestSimplifyRingKeepsMinimumValidRing(t *testing.T) {
	points := [][2]float64{
		{104.1, 30.6},
		{104.2, 30.7},
		{104.3, 30.8},
	}

	simplified := simplifyRing(points, 0.0015)

	if len(simplified) != 3 {
		t.Fatalf("len(simplified) = %d, want 3", len(simplified))
	}
}

func TestSelectAmapDistrictPrefersExactCityMatch(t *testing.T) {
	candidates := []amapDistrict{
		{
			Name:     "峨眉山市",
			Adcode:   "511181",
			Level:    "district",
			Polyline: "103.4,29.5;103.5,29.6;103.6,29.5",
		},
		{
			Name:     "眉山市",
			Adcode:   "511400",
			Level:    "city",
			Polyline: "103.8,30.0;103.9,30.1;104.0,30.0",
		},
	}

	district, ok := selectAmapDistrict(candidates, "眉山市")

	if !ok {
		t.Fatal("selectAmapDistrict() did not find a candidate")
	}
	if district.Name != "眉山市" {
		t.Fatalf("selected district = %q, want 眉山市", district.Name)
	}
}

func TestSelectAmapDistrictSkipsEmptyPolyline(t *testing.T) {
	candidates := []amapDistrict{
		{Name: "眉山市", Adcode: "511400", Level: "city"},
	}

	if _, ok := selectAmapDistrict(candidates, "眉山市"); ok {
		t.Fatal("selectAmapDistrict() selected a district without boundaries")
	}
}

func TestAmapQPSLimited(t *testing.T) {
	tests := []struct {
		payload amapDistrictResponse
		want    bool
	}{
		{
			payload: amapDistrictResponse{
				Info:     "CUQPS_HAS_EXCEEDED_THE_LIMIT",
				Infocode: "10021",
			},
			want: true,
		},
		{
			payload: amapDistrictResponse{
				Info:     "INVALID_USER_KEY",
				Infocode: "10001",
			},
			want: false,
		},
	}

	for _, test := range tests {
		if got := amapQPSLimited(test.payload); got != test.want {
			t.Fatalf("amapQPSLimited() = %v, want %v", got, test.want)
		}
	}
}

func TestUnwrapAmapErrorRemovesRequestURL(t *testing.T) {
	err := unwrapAmapError(&url.Error{
		Op:  "Get",
		URL: "https://restapi.amap.com/v3/config/district?key=secret-key",
		Err: errors.New("connection reset by peer"),
	})

	if strings.Contains(err.Error(), "secret-key") ||
		strings.Contains(err.Error(), "restapi.amap.com") {
		t.Fatalf("unwrapAmapError() leaked request URL: %v", err)
	}
}
