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
	geocodeStaleTTL       = 7 * 24 * time.Hour
	geocodeFailureTTL     = 30 * time.Second
	geocodeRetryAfterMS   = 400
)

type reverseGeocodeResult struct {
	Address  string
	Name     string
	Province string
	City     string
	District string
}

type geocodeCacheEntry struct {
	result     reverseGeocodeResult
	expiresAt  time.Time
	staleUntil time.Time
	retryAt    time.Time
}

type geocodeCache struct {
	mu      sync.Mutex
	entries map[string]geocodeCacheEntry
}

var reverseGeocodeCache = &geocodeCache{
	entries: make(map[string]geocodeCacheEntry),
}

func (c *geocodeCache) lookup(
	key string,
) (reverseGeocodeResult, bool, bool, time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok {
		return reverseGeocodeResult{}, false, false, time.Time{}
	}
	now := time.Now()
	if now.Before(entry.expiresAt) {
		return entry.result, true, true, time.Time{}
	}
	if entry.result.Address != "" && now.Before(entry.staleUntil) {
		return entry.result, false, true, entry.retryAt
	}
	if now.Before(entry.retryAt) {
		return reverseGeocodeResult{}, false, false, entry.retryAt
	}
	delete(c.entries, key)
	return reverseGeocodeResult{}, false, false, time.Time{}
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
		result:     result,
		expiresAt:  time.Now().Add(geocodeCacheTTL),
		staleUntil: time.Now().Add(geocodeStaleTTL),
	}
}

func (c *geocodeCache) setFailure(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	entry, ok := c.entries[key]
	if ok && entry.result.Address != "" {
		entry.retryAt = now.Add(geocodeFailureTTL)
		c.entries[key] = entry
		return
	}
	if len(c.entries) >= geocodeCacheLimit {
		for cacheKey, entry := range c.entries {
			if !now.Before(entry.staleUntil) {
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
		expiresAt:  now,
		staleUntil: now,
		retryAt:    now.Add(geocodeFailureTTL),
	}
}

type geocodeFlight struct {
	done chan struct{}
}

var geocodeFlights = struct {
	sync.Mutex
	entries map[string]*geocodeFlight
}{
	entries: make(map[string]*geocodeFlight),
}

func beginGeocodeFlight(key string) (*geocodeFlight, bool) {
	geocodeFlights.Lock()
	defer geocodeFlights.Unlock()
	if flight, ok := geocodeFlights.entries[key]; ok {
		return flight, false
	}
	flight := &geocodeFlight{done: make(chan struct{})}
	geocodeFlights.entries[key] = flight
	return flight, true
}

func finishGeocodeFlight(key string, flight *geocodeFlight) {
	geocodeFlights.Lock()
	defer geocodeFlights.Unlock()
	delete(geocodeFlights.entries, key)
	close(flight.done)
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

	location := geocodeLocation(longitude, latitude)
	result, fresh, hasResult, retryAt := reverseGeocodeCache.lookup(location)
	if hasResult {
		if !fresh && (retryAt.IsZero() || !time.Now().Before(retryAt)) {
			s.startReverseGeocodeRefresh(location, longitude, latitude)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled":  true,
			"address":  result.Address,
			"name":     result.Name,
			"province": result.Province,
			"city":     result.City,
			"district": result.District,
			"stale":    !fresh,
		})
		return
	}

	now := time.Now()
	if retryAt.IsZero() || !now.Before(retryAt) {
		s.startReverseGeocodeRefresh(location, longitude, latitude)
	}
	response := map[string]any{
		"enabled": true,
		"address": "",
		"pending": true,
	}
	if now.Before(retryAt) {
		response["retry_after_ms"] = int(retryAt.Sub(now).Milliseconds())
	} else {
		response["retry_after_ms"] = geocodeRetryAfterMS
	}
	writeJSON(w, http.StatusOK, response)
}

func geocodeLocation(longitude, latitude float64) string {
	return fmt.Sprintf("%.6f,%.6f", longitude, latitude)
}

func (s *Server) startReverseGeocodeRefresh(
	location string,
	longitude,
	latitude float64,
) {
	if strings.TrimSpace(s.cfg.AmapWebKey) == "" {
		return
	}
	flight, leader := beginGeocodeFlight(location)
	if !leader {
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := s.fetchReverseGeocode(ctx, location, longitude, latitude); err != nil {
			reverseGeocodeCache.setFailure(location)
		}
		finishGeocodeFlight(location, flight)
	}()
}

func (s *Server) reverseGeocode(
	ctx context.Context,
	longitude,
	latitude float64,
) (reverseGeocodeResult, error) {
	location := geocodeLocation(longitude, latitude)
	result, fresh, hasResult, retryAt := reverseGeocodeCache.lookup(location)
	if hasResult {
		if !fresh && (retryAt.IsZero() || !time.Now().Before(retryAt)) {
			s.startReverseGeocodeRefresh(location, longitude, latitude)
		}
		return result, nil
	}
	if !retryAt.IsZero() && time.Now().Before(retryAt) {
		return reverseGeocodeResult{}, fmt.Errorf("reverse geocode retry pending")
	}

	flight, leader := beginGeocodeFlight(location)
	if !leader {
		select {
		case <-flight.done:
		case <-ctx.Done():
			return reverseGeocodeResult{}, ctx.Err()
		}
	} else {
		result, err := s.fetchReverseGeocode(ctx, location, longitude, latitude)
		if err != nil {
			reverseGeocodeCache.setFailure(location)
		}
		finishGeocodeFlight(location, flight)
		if err != nil {
			return reverseGeocodeResult{}, err
		}
		return result, nil
	}

	if result, _, hasResult, _ := reverseGeocodeCache.lookup(location); hasResult {
		return result, nil
	}
	return reverseGeocodeResult{}, fmt.Errorf("reverse geocode unavailable")
}

func (s *Server) fetchReverseGeocode(
	ctx context.Context,
	location string,
	longitude,
	latitude float64,
) (reverseGeocodeResult, error) {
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
