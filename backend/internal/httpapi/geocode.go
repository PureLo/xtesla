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

	"xtesla/internal/store"
)

const (
	amapReverseGeocodeURL = "https://restapi.amap.com/v3/geocode/regeo"
	geocodeCacheLimit     = 2000
	geocodeCacheTTL       = 24 * time.Hour
)

type reverseGeocodeResult struct {
	Address  string
	Name     string
	Province string
	City     string
	District string
}

type geocodeCacheEntry struct {
	result    reverseGeocodeResult
	expiresAt time.Time
}

type geocodeCache struct {
	mu      sync.Mutex
	entries map[string]geocodeCacheEntry
}

var reverseGeocodeCache = &geocodeCache{
	entries: make(map[string]geocodeCacheEntry),
}

func (c *geocodeCache) get(key string) (reverseGeocodeResult, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok {
		return reverseGeocodeResult{}, false
	}
	if !time.Now().Before(entry.expiresAt) {
		delete(c.entries, key)
		return reverseGeocodeResult{}, false
	}
	return entry.result, true
}

func (c *geocodeCache) set(key string, result reverseGeocodeResult) {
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
		result:    result,
		expiresAt: time.Now().Add(geocodeCacheTTL),
	}
}

type amapAOI struct {
	Name     string `json:"name"`
	Distance string `json:"distance"`
}

type amapFlexString string

func (value *amapFlexString) UnmarshalJSON(data []byte) error {
	text := strings.TrimSpace(string(data))
	if text == "" || text == "null" {
		*value = ""
		return nil
	}
	var parsed string
	if err := json.Unmarshal(data, &parsed); err == nil {
		*value = amapFlexString(parsed)
		return nil
	}
	*value = ""
	return nil
}

type amapAddressComponent struct {
	Province amapFlexString `json:"province"`
	City     amapFlexString `json:"city"`
	District amapFlexString `json:"district"`
}

type amapReverseResponse struct {
	Status    string `json:"status"`
	Info      string `json:"info"`
	Infocode  string `json:"infocode"`
	Regeocode struct {
		FormattedAddress      string               `json:"formatted_address"`
		FormattedAddressCamel string               `json:"formattedAddress"`
		AddressComponent      amapAddressComponent `json:"addressComponent"`
		AOIs                  []amapAOI            `json:"aois"`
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

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	result, err := s.reverseGeocode(ctx, longitude, latitude)
	if err != nil {
		s.log.Warn("amap reverse geocode failed", "error", err)
		writeJSON(w, http.StatusOK, map[string]any{"enabled": true, "address": ""})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled":  true,
		"address":  result.Address,
		"name":     result.Name,
		"province": result.Province,
		"city":     result.City,
		"district": result.District,
	})
}

func (s *Server) reverseGeocode(
	ctx context.Context,
	longitude,
	latitude float64,
) (reverseGeocodeResult, error) {
	location := fmt.Sprintf("%.6f,%.6f", longitude, latitude)
	if cached, ok := reverseGeocodeCache.get(location); ok {
		return cached, nil
	}

	query := url.Values{}
	query.Set("key", s.cfg.AmapWebKey)
	query.Set("location", location)
	query.Set("radius", "1000")
	query.Set("extensions", "all")

	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		amapReverseGeocodeURL+"?"+query.Encode(),
		nil,
	)
	if err != nil {
		return reverseGeocodeResult{}, fmt.Errorf("build request: %w", err)
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return reverseGeocodeResult{}, fmt.Errorf("request: %w", err)
	}
	defer response.Body.Close()

	var payload amapReverseResponse
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return reverseGeocodeResult{}, fmt.Errorf("decode: %w", err)
	}

	address := strings.TrimSpace(payload.Regeocode.FormattedAddress)
	if address == "" {
		address = strings.TrimSpace(payload.Regeocode.FormattedAddressCamel)
	}
	if payload.Status != "1" || address == "" || address == "[]" {
		return reverseGeocodeResult{}, fmt.Errorf(
			"rejected: infocode=%s info=%s",
			payload.Infocode,
			payload.Info,
		)
	}

	result := reverseGeocodeResult{
		Address:  address,
		Name:     pickAOIName(payload.Regeocode.AOIs),
		Province: strings.TrimSpace(string(payload.Regeocode.AddressComponent.Province)),
		City:     strings.TrimSpace(string(payload.Regeocode.AddressComponent.City)),
		District: strings.TrimSpace(string(payload.Regeocode.AddressComponent.District)),
	}
	reverseGeocodeCache.set(location, result)
	return result, nil
}

func (s *Server) resolveFootprintPlace(
	ctx context.Context,
	latitude,
	longitude float64,
) (store.FootprintPlace, bool) {
	if strings.TrimSpace(s.cfg.AmapWebKey) == "" {
		return store.FootprintPlace{}, false
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	result, err := s.reverseGeocode(ctx, longitude, latitude)
	if err != nil {
		return store.FootprintPlace{}, false
	}
	if result.Province == "" && result.City == "" && result.District == "" {
		return store.FootprintPlace{}, false
	}
	return store.FootprintPlace{
		Province: result.Province,
		City:     result.City,
		District: result.District,
	}, true
}

func pickAOIName(aois []amapAOI) string {
	bestName := ""
	bestDistance := -1.0
	for _, aoi := range aois {
		name := strings.TrimSpace(aoi.Name)
		if name == "" {
			continue
		}
		distance, err := strconv.ParseFloat(aoi.Distance, 64)
		if err != nil {
			distance = 1e9
		}
		if bestName == "" || distance < bestDistance {
			bestName = name
			bestDistance = distance
		}
	}
	return bestName
}
