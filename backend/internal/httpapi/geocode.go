package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	amapReverseGeocodeURL = "https://restapi.amap.com/v3/geocode/regeo"
	geocodeCacheLimit     = 2000
	geocodeCacheTTL       = 24 * time.Hour
)

type geocodeCacheEntry struct {
	address   string
	expiresAt time.Time
}

type geocodeCache struct {
	mu      sync.Mutex
	entries map[string]geocodeCacheEntry
}

var reverseGeocodeCache = &geocodeCache{
	entries: make(map[string]geocodeCacheEntry),
}

func (c *geocodeCache) get(key string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok {
		return "", false
	}
	if !time.Now().Before(entry.expiresAt) {
		delete(c.entries, key)
		return "", false
	}
	return entry.address, true
}

func (c *geocodeCache) set(key, value string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.entries) >= geocodeCacheLimit {
		now := time.Now()
		for cacheKey, entry := range c.entries {
			if !now.Before(entry.expiresAt) {
				delete(c.entries, cacheKey)
			}
		}
		if len(c.entries) >= geocodeCacheLimit {
			for cacheKey := range c.entries {
				delete(c.entries, cacheKey)
				break
			}
		}
	}
	c.entries[key] = geocodeCacheEntry{
		address:   value,
		expiresAt: time.Now().Add(geocodeCacheTTL),
	}
}

type amapReverseResponse struct {
	Status    string `json:"status"`
	Info      string `json:"info"`
	Infocode  string `json:"infocode"`
	Regeocode struct {
		FormattedAddress      string `json:"formatted_address"`
		FormattedAddressCamel string `json:"formattedAddress"`
	} `json:"regeocode"`
}

func (s *Server) handleReverseGeocode(w http.ResponseWriter, r *http.Request) {
	latitude, latErr := strconv.ParseFloat(r.URL.Query().Get("lat"), 64)
	longitude, lngErr := strconv.ParseFloat(r.URL.Query().Get("lng"), 64)
	if latErr != nil || lngErr != nil ||
		latitude < -90 || latitude > 90 ||
		longitude < -180 || longitude > 180 {
		writeError(w, http.StatusBadRequest, "经纬度无效")
		return
	}

	if strings.TrimSpace(s.cfg.AmapWebKey) == "" {
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled": false,
			"address": "",
		})
		return
	}

	location := fmt.Sprintf("%.6f,%.6f", longitude, latitude)
	if address, ok := reverseGeocodeCache.get(location); ok {
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled": true,
			"address": address,
		})
		return
	}

	query := url.Values{}
	query.Set("key", s.cfg.AmapWebKey)
	query.Set("location", location)
	query.Set("radius", "1000")
	query.Set("extensions", "base")

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		amapReverseGeocodeURL+"?"+query.Encode(),
		nil,
	)
	if err != nil {
		s.internalError(w, "build amap geocode request", err)
		return
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		s.log.Error("amap reverse geocode request", "error", err)
		writeJSON(w, http.StatusOK, map[string]any{"enabled": true, "address": ""})
		return
	}
	defer response.Body.Close()

	var payload amapReverseResponse
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		s.log.Error("decode amap reverse geocode response", "error", err)
		writeJSON(w, http.StatusOK, map[string]any{"enabled": true, "address": ""})
		return
	}

	address := strings.TrimSpace(payload.Regeocode.FormattedAddress)
	if address == "" {
		address = strings.TrimSpace(payload.Regeocode.FormattedAddressCamel)
	}
	if payload.Status != "1" || address == "" || address == "[]" {
		s.log.Warn("amap reverse geocode rejected",
			"infocode", payload.Infocode,
			"info", payload.Info,
		)
		writeJSON(w, http.StatusOK, map[string]any{"enabled": true, "address": ""})
		return
	}

	reverseGeocodeCache.set(location, address)
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled": true,
		"address": address,
	})
}
