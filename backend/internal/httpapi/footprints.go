package httpapi

import (
	"context"
	"net/http"
	"time"

	"xtesla/internal/store"
)

const (
	footprintsCacheTTL      = 5 * time.Minute
	footprintsPartialTTL    = 15 * time.Second
	footprintsStaleTTL      = 24 * time.Hour
	footprintsRetryDelay    = 30 * time.Second
	footprintsCacheLimit    = 8
	footprintsRefreshWindow = 25 * time.Second
)

type footprintsCacheEntry struct {
	data       store.Footprints
	expiresAt  time.Time
	staleUntil time.Time
	updatedAt  time.Time
	refreshing bool
	retryAt    time.Time
}

type footprintsResponse struct {
	store.Footprints
	Refreshing   bool       `json:"refreshing,omitempty"`
	Stale        bool       `json:"stale,omitempty"`
	UpdatedAt    *time.Time `json:"updated_at,omitempty"`
	RetryAfterMS int        `json:"retry_after_ms,omitempty"`
}

func (s *Server) handleVehicleFootprints(w http.ResponseWriter, r *http.Request) {
	carID, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	forceRefresh := r.URL.Query().Get("refresh") == "1"
	now := time.Now()

	s.footprintsMu.Lock()
	entry, found := s.footprints[carID]
	var snapshot footprintsCacheEntry
	if found {
		snapshot = *entry
	}
	s.footprintsMu.Unlock()

	if found {
		fresh := now.Before(snapshot.expiresAt) && !forceRefresh
		if fresh {
			writeFootprintsResponse(w, &snapshot, false, now)
			return
		}
		if forceRefresh || now.After(snapshot.retryAt) {
			s.startFootprintsRefresh(carID)
		}
		writeFootprintsResponse(w, &snapshot, !now.Before(snapshot.expiresAt), now)
		return
	}

	s.startFootprintsRefresh(carID)
	writeFootprintsResponse(w, &footprintsCacheEntry{
		data:       emptyFootprints(),
		expiresAt:  now,
		staleUntil: now,
		refreshing: s.store != nil,
	}, true, now)
}

func (s *Server) startFootprintsRefresh(carID int) {
	if s.store == nil {
		return
	}
	s.footprintsMu.Lock()
	if _, ok := s.footprintJobs[carID]; ok {
		s.footprintsMu.Unlock()
		return
	}
	s.footprintJobs[carID] = struct{}{}
	if entry := s.footprints[carID]; entry != nil {
		entry.refreshing = true
	}
	s.footprintsMu.Unlock()

	go func() {
		defer func() {
			s.footprintsMu.Lock()
			delete(s.footprintJobs, carID)
			s.footprintsMu.Unlock()
		}()

		ctx, cancel := context.WithTimeout(context.Background(), footprintsRefreshWindow)
		defer cancel()

		if partial, err := s.store.Footprints(ctx, carID, nil); err == nil {
			s.storeFootprintsPartial(carID, partial)
		}

		full, err := s.store.Footprints(ctx, carID, s.resolveFootprintPlace)
		if err != nil {
			s.failFootprintsRefresh(carID)
			return
		}
		s.storeFootprintsFinal(carID, full)
	}()
}

func (s *Server) storeFootprintsPartial(carID int, data store.Footprints) {
	now := time.Now()
	s.footprintsMu.Lock()
	defer s.footprintsMu.Unlock()
	entry := s.footprints[carID]
	if entry == nil {
		entry = &footprintsCacheEntry{}
		s.footprints[carID] = entry
	}
	entry.data = data
	entry.expiresAt = now.Add(footprintsPartialTTL)
	entry.staleUntil = now.Add(footprintsStaleTTL)
	entry.updatedAt = now
	entry.refreshing = true
	entry.retryAt = time.Time{}
	s.evictFootprintsLocked(carID)
}

func (s *Server) storeFootprintsFinal(carID int, data store.Footprints) {
	now := time.Now()
	s.footprintsMu.Lock()
	defer s.footprintsMu.Unlock()
	entry := s.footprints[carID]
	if entry == nil {
		entry = &footprintsCacheEntry{}
		s.footprints[carID] = entry
	}
	entry.data = data
	entry.expiresAt = now.Add(footprintsCacheTTL)
	entry.staleUntil = now.Add(footprintsStaleTTL)
	entry.updatedAt = now
	entry.refreshing = false
	entry.retryAt = time.Time{}
	s.evictFootprintsLocked(carID)
}

func (s *Server) failFootprintsRefresh(carID int) {
	now := time.Now()
	s.footprintsMu.Lock()
	defer s.footprintsMu.Unlock()
	entry := s.footprints[carID]
	if entry == nil {
		entry = &footprintsCacheEntry{
			data:       emptyFootprints(),
			expiresAt:  now,
			staleUntil: now,
		}
		s.footprints[carID] = entry
	}
	entry.refreshing = false
	entry.retryAt = now.Add(footprintsRetryDelay)
	s.evictFootprintsLocked(carID)
}

func (s *Server) evictFootprintsLocked(keepCarID int) {
	if len(s.footprints) <= footprintsCacheLimit {
		return
	}
	now := time.Now()
	for carID, entry := range s.footprints {
		if carID != keepCarID && now.After(entry.staleUntil) {
			delete(s.footprints, carID)
		}
	}
	for len(s.footprints) > footprintsCacheLimit {
		oldestID := 0
		var oldestAt time.Time
		for carID, entry := range s.footprints {
			if carID == keepCarID {
				continue
			}
			if oldestID == 0 || entry.updatedAt.Before(oldestAt) {
				oldestID = carID
				oldestAt = entry.updatedAt
			}
		}
		if oldestID == 0 {
			return
		}
		delete(s.footprints, oldestID)
	}
}

func writeFootprintsResponse(
	w http.ResponseWriter,
	entry *footprintsCacheEntry,
	stale bool,
	now time.Time,
) {
	response := footprintsResponse{
		Footprints: entry.data,
		Refreshing: entry.refreshing,
		Stale:      stale && !entry.updatedAt.IsZero(),
	}
	if response.Provinces == nil {
		response.Provinces = []store.FootprintProvince{}
	}
	if !entry.updatedAt.IsZero() {
		updatedAt := entry.updatedAt
		response.UpdatedAt = &updatedAt
	}
	if now.Before(entry.retryAt) {
		response.RetryAfterMS = int(entry.retryAt.Sub(now).Milliseconds())
	}
	if response.RetryAfterMS < 0 {
		response.RetryAfterMS = 0
	}
	writeJSON(w, http.StatusOK, response)
}

func emptyFootprints() store.Footprints {
	return store.Footprints{
		Provinces: []store.FootprintProvince{},
	}
}
