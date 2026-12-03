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
		"/api/geocode/reverse?lat=30.5045&lng=104.0871",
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
		"/api/geocode/reverse?lat=100&lng=104.0871",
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
	cache.set("30.504500,104.087100", "测试地址")

	address, ok := cache.get("30.504500,104.087100")
	if !ok || address != "测试地址" {
		t.Fatalf("cache get = %q, %v; want 测试地址, true", address, ok)
	}

	cache.mu.Lock()
	cache.entries["30.504500,104.087100"] = geocodeCacheEntry{
		address:   "过期地址",
		expiresAt: time.Now().Add(-time.Second),
	}
	cache.mu.Unlock()

	if _, ok := cache.get("30.504500,104.087100"); ok {
		t.Fatal("expired cache entry should miss")
	}
}
