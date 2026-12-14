package httpapi

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"xtesla/internal/config"
)

func TestReverseGeocodeDisabled(t *testing.T) {
	server := &Server{
		cfg: config.Config{},
		log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	request := httptest.NewRequest(
		http.MethodGet,
		"/api/geocode/reverse?lat=0&lng=0",
		nil,
	)
	recorder := httptest.NewRecorder()

	server.handleReverseGeocode(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	var payload struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.Enabled {
		t.Fatal("enabled = true, want false when AMAP_WEB_SERVICE_KEY is empty")
	}
}

func TestReverseGeocodeInvalidCoordinates(t *testing.T) {
	server := &Server{
		cfg: config.Config{},
		log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	request := httptest.NewRequest(
		http.MethodGet,
		"/api/geocode/reverse?lat=100&lng=0",
		nil,
	)
	recorder := httptest.NewRecorder()

	server.handleReverseGeocode(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadRequest)
	}
}

func TestGeocodeCacheTTL(t *testing.T) {
	cache := &geocodeCache{
		entries: make(map[string]geocodeCacheEntry),
	}
	cache.set("0.000000,0.000000", reverseGeocodeResult{
		Address:  "测试地址",
		Name:     "测试地点",
		Province: "测试省",
		City:     "测试市",
		District: "测试区",
	})

	result, fresh, ok, _ := cache.lookup("0.000000,0.000000")
	if !ok ||
		!fresh ||
		result.Address != "测试地址" ||
		result.Name != "测试地点" ||
		result.Province != "测试省" ||
		result.City != "测试市" {
		t.Fatalf(
			"cache get = %+v, %v; want 测试地址, 测试地点, 测试省, 测试市, true",
			result,
			ok,
		)
	}

	cache.mu.Lock()
	cache.entries["0.000000,0.000000"] = geocodeCacheEntry{
		result: reverseGeocodeResult{
			Address: "过期地址",
			Name:    "过期地点",
		},
		expiresAt:  time.Now().Add(-time.Second),
		staleUntil: time.Now().Add(-time.Second),
	}
	cache.mu.Unlock()

	if _, _, ok, _ := cache.lookup("0.000000,0.000000"); ok {
		t.Fatal("expired cache entry should miss")
	}
}

func TestPickAOIName(t *testing.T) {
	aois := []amapAOI{
		{Name: "外围园区", Distance: "120.5"},
		{Name: "测试园区", Distance: "0"},
		{Name: "", Distance: "0"},
	}

	if name := pickAOIName(aois); name != "测试园区" {
		t.Fatalf("pickAOIName() = %q, want 测试园区", name)
	}
	if name := pickAOIName(nil); name != "" {
		t.Fatalf("pickAOIName(nil) = %q, want empty", name)
	}
}

func TestAmapAddressComponentFlexibleCity(t *testing.T) {
	var component amapAddressComponent
	if err := json.Unmarshal([]byte(`{
		"province": "测试省",
		"city": [],
		"district": "测试区"
	}`), &component); err != nil {
		t.Fatalf("decode address component: %v", err)
	}
	if component.Province != "测试省" || component.City != "" ||
		component.District != "测试区" {
		t.Fatalf("address component = %+v", component)
	}
}
