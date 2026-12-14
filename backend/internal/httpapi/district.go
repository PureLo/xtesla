package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	amapDistrictURL      = "https://restapi.amap.com/v3/config/district"
	districtCacheTTL     = 7 * 24 * time.Hour
	districtStaleTTL     = 30 * 24 * time.Hour
	districtFailureTTL   = 30 * time.Second
	districtCacheSize    = 100
	districtTolerance    = 0.0015
	districtMinGap       = 350 * time.Millisecond
	districtRetryAfterMS = 400
)

type districtBoundary struct {
	Name       string         `json:"name"`
	Adcode     string         `json:"adcode"`
	Boundaries [][][2]float64 `json:"-"`
}

type districtCacheEntry struct {
	boundary   districtBoundary
	expiresAt  time.Time
	staleUntil time.Time
	retryAt    time.Time
}

type amapDistrictResponse struct {
	Status    string         `json:"status"`
	Info      string         `json:"info"`
	Infocode  string         `json:"infocode"`
	Districts []amapDistrict `json:"districts"`
}

type amapDistrict struct {
	Name     string `json:"name"`
	Adcode   string `json:"adcode"`
	Level    string `json:"level"`
	Polyline string `json:"polyline"`
}

var districtCache = struct {
	sync.Mutex
	entries map[string]districtCacheEntry
}{
	entries: make(map[string]districtCacheEntry),
}

var districtRequestPace = struct {
	sync.Mutex
	next time.Time
}{}

type districtFlight struct {
	done     chan struct{}
	boundary districtBoundary
	err      error
}

var districtFlights = struct {
	sync.Mutex
	entries map[string]*districtFlight
}{
	entries: make(map[string]*districtFlight),
}

func (s *Server) handleDistrict(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" || len([]rune(name)) > 80 {
		writeError(w, http.StatusBadRequest, "城市名称无效")
		return
	}
	if strings.TrimSpace(s.cfg.AmapWebKey) == "" {
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled":    false,
			"name":       name,
			"boundaries": [][][2]float64{},
		})
		return
	}

	now := time.Now()
	boundary, fresh, hasBoundary, retryAt := getCachedDistrict(name)
	if hasBoundary {
		if !fresh && (retryAt.IsZero() || !now.Before(retryAt)) {
			s.startDistrictRefresh(name)
		}
		writeDistrictResponse(w, name, boundary, !fresh, false, time.Time{})
		return
	}
	if retryAt.IsZero() || !now.Before(retryAt) {
		s.startDistrictRefresh(name)
	}
	writeDistrictResponse(w, name, districtBoundary{}, false, true, retryAt)
}

func (s *Server) resolveDistrict(
	ctx context.Context,
	name string,
) (districtBoundary, error) {
	if cached, _, ok, _ := getCachedDistrict(name); ok {
		return cached, nil
	}

	flight, leader := beginDistrictFlight(name)
	if !leader {
		select {
		case <-flight.done:
			return flight.boundary, flight.err
		case <-ctx.Done():
			return districtBoundary{}, ctx.Err()
		}
	}

	boundary, err := s.fetchDistrictBoundary(ctx, name)
	finishDistrictFlight(name, flight, boundary, err)
	return boundary, err
}

func (s *Server) startDistrictRefresh(name string) {
	if strings.TrimSpace(s.cfg.AmapWebKey) == "" {
		return
	}
	flight, leader := beginDistrictFlight(name)
	if !leader {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		boundary, err := s.fetchDistrictBoundary(ctx, name)
		if err != nil {
			s.log.Warn("amap district refresh", "error", err)
			setDistrictFailure(name)
		}
		finishDistrictFlight(name, flight, boundary, err)
	}()
}

func writeDistrictResponse(
	w http.ResponseWriter,
	name string,
	boundary districtBoundary,
	stale bool,
	pending bool,
	retryAt time.Time,
) {
	if boundary.Name == "" {
		boundary.Name = name
	}
	boundaries := boundary.Boundaries
	if boundaries == nil {
		boundaries = [][][2]float64{}
	}
	response := map[string]any{
		"enabled":    true,
		"name":       boundary.Name,
		"adcode":     boundary.Adcode,
		"boundaries": boundaries,
	}
	if stale {
		response["stale"] = true
	}
	if pending {
		response["pending"] = true
	}
	if !retryAt.IsZero() {
		retryAfter := time.Until(retryAt)
		if retryAfter < 0 {
			retryAfter = 0
		}
		response["retry_after_ms"] = int(retryAfter.Milliseconds())
	} else if pending {
		response["retry_after_ms"] = districtRetryAfterMS
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) fetchDistrictBoundary(
	ctx context.Context,
	name string,
) (districtBoundary, error) {
	var (
		payload    amapDistrictResponse
		requestErr error
	)
	for attempt := 0; attempt < 3; attempt++ {
		if requestErr = waitForDistrictSlot(ctx); requestErr != nil {
			break
		}
		payload, requestErr = s.queryAmapDistrict(ctx, name)
		if requestErr != nil {
			if ctx.Err() == nil && attempt < 2 {
				continue
			}
			break
		}
		if payload.Status == "1" && len(payload.Districts) > 0 {
			break
		}
		if attempt < 2 && amapQPSLimited(payload) {
			continue
		}
		break
	}

	if requestErr != nil {
		setDistrictFailure(name)
		return districtBoundary{}, requestErr
	}
	if payload.Status != "1" || len(payload.Districts) == 0 {
		s.log.Warn("amap district rejected",
			"infocode", payload.Infocode,
			"info", payload.Info,
		)
		setDistrictFailure(name)
		return districtBoundary{}, nil
	}

	district, ok := selectAmapDistrict(payload.Districts, name)
	if !ok {
		setDistrictFailure(name)
		return districtBoundary{}, nil
	}
	boundary := districtBoundary{
		Name:       strings.TrimSpace(district.Name),
		Adcode:     strings.TrimSpace(district.Adcode),
		Boundaries: parseAmapPolyline(district.Polyline),
	}
	if boundary.Name == "" {
		boundary.Name = name
	}
	if len(boundary.Boundaries) > 0 {
		setCachedDistrict(name, boundary)
	} else {
		setDistrictFailure(name)
	}
	return boundary, nil
}

func beginDistrictFlight(name string) (*districtFlight, bool) {
	districtFlights.Lock()
	defer districtFlights.Unlock()
	if flight, ok := districtFlights.entries[name]; ok {
		return flight, false
	}
	flight := &districtFlight{done: make(chan struct{})}
	districtFlights.entries[name] = flight
	return flight, true
}

func finishDistrictFlight(
	name string,
	flight *districtFlight,
	boundary districtBoundary,
	err error,
) {
	districtFlights.Lock()
	defer districtFlights.Unlock()
	flight.boundary = boundary
	flight.err = err
	delete(districtFlights.entries, name)
	close(flight.done)
}

func (s *Server) queryAmapDistrict(
	ctx context.Context,
	name string,
) (amapDistrictResponse, error) {
	query := url.Values{}
	query.Set("key", s.cfg.AmapWebKey)
	query.Set("keywords", name)
	query.Set("subdistrict", "0")
	query.Set("extensions", "all")
	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		amapDistrictURL+"?"+query.Encode(),
		nil,
	)
	if err != nil {
		return amapDistrictResponse{}, err
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return amapDistrictResponse{}, unwrapAmapError(err)
	}
	defer response.Body.Close()

	var payload amapDistrictResponse
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return amapDistrictResponse{}, err
	}
	return payload, nil
}

func unwrapAmapError(err error) error {
	var requestError *url.Error
	if errors.As(err, &requestError) && requestError.Err != nil {
		return requestError.Err
	}
	return err
}

func waitForDistrictSlot(ctx context.Context) error {
	districtRequestPace.Lock()
	now := time.Now()
	if districtRequestPace.next.Before(now) {
		districtRequestPace.next = now
	}
	slot := districtRequestPace.next
	districtRequestPace.next = slot.Add(districtMinGap)
	districtRequestPace.Unlock()

	delay := time.Until(slot)
	if delay <= 0 {
		return nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func amapQPSLimited(payload amapDistrictResponse) bool {
	info := strings.ToUpper(payload.Info)
	return payload.Infocode == "10021" ||
		strings.Contains(info, "CUQPS") ||
		strings.Contains(info, "QPS")
}

func writeEmptyDistrict(w http.ResponseWriter, name string) {
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled":    true,
		"name":       name,
		"boundaries": [][][2]float64{},
	})
}

func selectAmapDistrict(
	candidates []amapDistrict,
	name string,
) (amapDistrict, bool) {
	best := -1
	bestScore := -1
	for index, district := range candidates {
		if len(parseAmapPolyline(district.Polyline)) == 0 {
			continue
		}
		score := 0
		if strings.TrimSpace(district.Name) == name {
			score += 4
		}
		switch strings.TrimSpace(district.Level) {
		case "province":
			score += 3
		case "city":
			score += 2
		}
		if len(strings.TrimSpace(district.Polyline)) > 0 {
			score++
		}
		if score > bestScore {
			best = index
			bestScore = score
		}
	}
	if best < 0 {
		return amapDistrict{}, false
	}
	return candidates[best], true
}

func parseAmapPolyline(value string) [][][2]float64 {
	rings := strings.Split(value, "|")
	boundaries := make([][][2]float64, 0, len(rings))
	for _, ring := range rings {
		pairs := strings.Split(ring, ";")
		points := make([][2]float64, 0, len(pairs))
		for _, pair := range pairs {
			longitudeText, latitudeText, ok := strings.Cut(pair, ",")
			if !ok {
				continue
			}
			longitude, longitudeErr := strconv.ParseFloat(
				strings.TrimSpace(longitudeText),
				64,
			)
			latitude, latitudeErr := strconv.ParseFloat(
				strings.TrimSpace(latitudeText),
				64,
			)
			if longitudeErr != nil || latitudeErr != nil {
				continue
			}
			points = append(points, [2]float64{longitude, latitude})
		}
		if len(points) >= 3 {
			boundaries = append(
				boundaries,
				simplifyRing(points, districtTolerance),
			)
		}
	}
	return boundaries
}

func simplifyRing(points [][2]float64, tolerance float64) [][2]float64 {
	if len(points) <= 3 || tolerance <= 0 {
		return points
	}

	keep := make([]bool, len(points))
	keep[0] = true
	keep[len(points)-1] = true
	type span struct {
		start int
		end   int
	}
	stack := []span{{start: 0, end: len(points) - 1}}
	toleranceSquared := tolerance * tolerance

	for len(stack) > 0 {
		current := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if current.end <= current.start+1 {
			continue
		}

		bestDistance := -1.0
		bestIndex := -1
		for index := current.start + 1; index < current.end; index++ {
			distance := pointSegmentDistanceSquared(
				points[index],
				points[current.start],
				points[current.end],
			)
			if distance > bestDistance {
				bestDistance = distance
				bestIndex = index
			}
		}
		if bestIndex < 0 || bestDistance <= toleranceSquared {
			continue
		}
		keep[bestIndex] = true
		stack = append(
			stack,
			span{start: current.start, end: bestIndex},
			span{start: bestIndex, end: current.end},
		)
	}

	simplified := make([][2]float64, 0, len(points))
	for index, point := range points {
		if keep[index] {
			simplified = append(simplified, point)
		}
	}
	if len(simplified) < 3 {
		return points
	}
	return simplified
}

func pointSegmentDistanceSquared(
	point [2]float64,
	start [2]float64,
	end [2]float64,
) float64 {
	deltaX := end[0] - start[0]
	deltaY := end[1] - start[1]
	denominator := deltaX*deltaX + deltaY*deltaY
	if denominator == 0 {
		deltaX = point[0] - start[0]
		deltaY = point[1] - start[1]
		return deltaX*deltaX + deltaY*deltaY
	}

	position := ((point[0]-start[0])*deltaX + (point[1]-start[1])*deltaY) /
		denominator
	position = math.Max(0, math.Min(1, position))
	projectedX := start[0] + position*deltaX
	projectedY := start[1] + position*deltaY
	deltaX = point[0] - projectedX
	deltaY = point[1] - projectedY
	return deltaX*deltaX + deltaY*deltaY
}

func getCachedDistrict(
	name string,
) (districtBoundary, bool, bool, time.Time) {
	districtCache.Lock()
	defer districtCache.Unlock()
	key := strings.TrimSpace(name)
	entry, ok := districtCache.entries[key]
	if !ok {
		return districtBoundary{}, false, false, time.Time{}
	}
	now := time.Now()
	if now.Before(entry.expiresAt) {
		return entry.boundary, true, true, time.Time{}
	}
	if len(entry.boundary.Boundaries) > 0 && now.Before(entry.staleUntil) {
		return entry.boundary, false, true, entry.retryAt
	}
	if now.Before(entry.retryAt) {
		return districtBoundary{}, false, false, entry.retryAt
	}
	delete(districtCache.entries, key)
	return districtBoundary{}, false, false, time.Time{}
}

func setCachedDistrict(name string, boundary districtBoundary) {
	districtCache.Lock()
	defer districtCache.Unlock()
	if len(districtCache.entries) >= districtCacheSize {
		now := time.Now()
		for key, entry := range districtCache.entries {
			if !now.Before(entry.expiresAt) {
				delete(districtCache.entries, key)
			}
		}
		if len(districtCache.entries) >= districtCacheSize {
			for key := range districtCache.entries {
				delete(districtCache.entries, key)
				break
			}
		}
	}
	districtCache.entries[strings.TrimSpace(name)] = districtCacheEntry{
		boundary:   boundary,
		expiresAt:  time.Now().Add(districtCacheTTL),
		staleUntil: time.Now().Add(districtStaleTTL),
	}
}

func setDistrictFailure(name string) {
	districtCache.Lock()
	defer districtCache.Unlock()
	key := strings.TrimSpace(name)
	now := time.Now()
	entry, ok := districtCache.entries[key]
	if ok && len(entry.boundary.Boundaries) > 0 {
		entry.retryAt = now.Add(districtFailureTTL)
		districtCache.entries[key] = entry
		return
	}
	if len(districtCache.entries) >= districtCacheSize {
		for cacheKey, entry := range districtCache.entries {
			if !now.Before(entry.staleUntil) {
				delete(districtCache.entries, cacheKey)
			}
		}
		if len(districtCache.entries) >= districtCacheSize {
			for cacheKey := range districtCache.entries {
				delete(districtCache.entries, cacheKey)
				break
			}
		}
	}
	districtCache.entries[key] = districtCacheEntry{
		expiresAt:  now,
		staleUntil: now,
		retryAt:    now.Add(districtFailureTTL),
	}
}
