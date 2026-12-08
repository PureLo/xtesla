package httpapi

import (
	"context"
	"net/http"
	"time"

	"xtesla/internal/store"
)

const footprintsCacheTTL = 5 * time.Minute

type footprintsCacheEntry struct {
	data      store.Footprints
	expiresAt time.Time
}

func (s *Server) handleVehicleFootprints(w http.ResponseWriter, r *http.Request) {
	carID, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	forceRefresh := r.URL.Query().Get("refresh") == "1"

	if !forceRefresh {
		s.footprintsMu.Lock()
		entry, found := s.footprints[carID]
		s.footprintsMu.Unlock()
		if found && time.Now().Before(entry.expiresAt) {
			writeJSON(w, http.StatusOK, entry.data)
			return
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()

	data, err := s.store.Footprints(ctx, carID, s.resolveFootprintPlace)
	if err != nil {
		s.internalError(w, "vehicle footprints", err)
		return
	}

	s.footprintsMu.Lock()
	s.footprints[carID] = footprintsCacheEntry{
		data:      data,
		expiresAt: time.Now().Add(footprintsCacheTTL),
	}
	s.footprintsMu.Unlock()

	writeJSON(w, http.StatusOK, data)
}
