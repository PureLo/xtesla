package httpapi

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"xtesla/internal/config"
	"xtesla/internal/mqttstate"
	"xtesla/internal/store"
)

var (
	tailscaleIPv4 = netip.MustParsePrefix("100.64.0.0/10")
	tailscaleIPv6 = netip.MustParsePrefix("fd7a:115c:a1e0::/48")
)

type Server struct {
	cfg           config.Config
	store         *store.Store
	sentry        *store.SentryReader
	statusMQTT    *mqttstate.Reader
	mux           *http.ServeMux
	log           *slog.Logger
	footprintsMu  sync.Mutex
	footprints    map[int]*footprintsCacheEntry
	footprintJobs map[int]struct{}
	batteryCache  *ttlCache[store.BatteryRangeHistory]
	calendarCache *ttlCache[store.CalendarStats]
	tracksCache   *ttlCache[store.TrackRange]
}

func New(cfg config.Config, dataStore *store.Store, logger *slog.Logger) *Server {
	server := &Server{
		cfg:    cfg,
		store:  dataStore,
		sentry: store.NewSentryReader(cfg.SentryDBPath, cfg.Location),
		statusMQTT: mqttstate.New(
			cfg.MQTTHost,
			cfg.MQTTPort,
			cfg.MQTTUsername,
			cfg.MQTTPassword,
			10*time.Second,
			time.Second,
		),
		mux:           http.NewServeMux(),
		log:           logger,
		footprints:    make(map[int]*footprintsCacheEntry),
		footprintJobs: make(map[int]struct{}),
		batteryCache:  newTTLCache[store.BatteryRangeHistory](32, 60*time.Second),
		calendarCache: newTTLCache[store.CalendarStats](48, 60*time.Second),
		tracksCache:   newTTLCache[store.TrackRange](32, 30*time.Second),
	}
	server.routes()
	return server
}

func (s *Server) Handler() http.Handler {
	return s.recoverer(
		s.logRequests(
			s.securityHeaders(
				s.requireAllowedHost(s.gzipResponses(s.mux)),
			),
		),
	)
}

// Start warms the MQTT state cache before serving and keeps it fresh in the
// background. The HTTP status handler can then always answer from cache
// instead of blocking on a broker round-trip.
func (s *Server) Start(ctx context.Context) {
	if s.statusMQTT != nil {
		warmCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
		s.warmStatus(warmCtx)
		cancel()
	}

	go func() {
		s.warmFootprints(ctx)
		s.warmSentry(ctx)
	}()

	if s.statusMQTT == nil {
		return
	}

	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				warmCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
				s.warmStatus(warmCtx)
				cancel()
			}
		}
	}()
}

func (s *Server) warmFootprints(ctx context.Context) {
	vehicles, err := s.store.ListVehicles(ctx)
	if err != nil {
		s.log.Debug("warm footprints", "error", err)
		return
	}
	for _, vehicle := range vehicles {
		if ctx.Err() != nil {
			return
		}
		s.startFootprintsRefresh(vehicle.ID)
	}
}

func (s *Server) warmSentry(ctx context.Context) {
	if s.sentry == nil {
		return
	}
	s.sentry.Warm(ctx)
}

func (s *Server) warmStatus(ctx context.Context) {
	vehicles, err := s.store.ListVehicles(ctx)
	if err != nil {
		s.log.Debug("warm vehicle status", "error", err)
		return
	}
	for _, vehicle := range vehicles {
		if ctx.Err() != nil {
			return
		}
		if err := s.statusMQTT.Refresh(ctx, vehicle.ID); err != nil {
			s.log.Debug("mqtt status warmup unavailable", "car_id", vehicle.ID, "error", err)
		}
	}
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/health", s.handleHealth)

	s.mux.HandleFunc("GET /api/vehicles", s.handleVehicles)
	s.mux.HandleFunc("GET /api/vehicles/{id}/status", s.handleVehicleStatus)
	s.mux.HandleFunc("GET /api/vehicles/{id}/activity", s.handleVehicleActivity)
	s.mux.HandleFunc("GET /api/vehicles/{id}/battery-range", s.handleVehicleBatteryRange)
	s.mux.HandleFunc("GET /api/vehicles/{id}/drives", s.handleVehicleDrives)
	s.mux.HandleFunc("GET /api/vehicles/{id}/stats", s.handleVehicleStats)
	s.mux.HandleFunc("GET /api/vehicles/{id}/calendar", s.handleVehicleCalendar)
	s.mux.HandleFunc("GET /api/vehicles/{id}/tracks", s.handleVehicleTracks)
	s.mux.HandleFunc("GET /api/vehicles/{id}/footprints", s.handleVehicleFootprints)
	s.mux.HandleFunc("GET /api/vehicles/{id}/sentry", s.handleVehicleSentry)
	s.mux.HandleFunc("GET /api/vehicles/{id}/sentry/alert", s.handleVehicleSentryAlert)
	s.mux.HandleFunc("GET /api/vehicles/{id}/charges", s.handleVehicleCharges)
	s.mux.HandleFunc("GET /api/vehicles/{id}/charges/map", s.handleVehicleChargeMap)
	s.mux.HandleFunc("GET /api/drives/{id}", s.handleDrive)
	s.mux.HandleFunc("GET /api/charges/{id}", s.handleCharge)
	s.mux.HandleFunc("GET /api/geocode/reverse", s.handleReverseGeocode)
	s.mux.HandleFunc("GET /api/geocode/district", s.handleDistrict)

	s.mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "接口不存在")
	})
	s.mux.HandleFunc("/", s.handleStatic)
}

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	clean := path.Clean("/" + r.URL.Path)
	file := filepath.Join(s.cfg.WebDist, filepath.FromSlash(strings.TrimPrefix(clean, "/")))
	if info, err := os.Stat(file); err == nil && !info.IsDir() {
		if strings.HasSuffix(clean, ".webmanifest") {
			w.Header().Set("Content-Type", "application/manifest+json")
		}
		if strings.HasPrefix(clean, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else if strings.HasPrefix(clean, "/vehicle-") {
			w.Header().Set("Cache-Control", "public, max-age=604800")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		http.ServeFile(w, r, file)
		return
	}

	indexFile := filepath.Join(s.cfg.WebDist, "index.html")
	if _, err := os.Stat(indexFile); err != nil {
		http.Error(w, "frontend not built", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, indexFile)
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requireAllowedHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isAllowedRequestHost(r.Host) {
			next.ServeHTTP(w, r)
			return
		}
		writeError(w, http.StatusForbidden, "仅允许通过 localhost 或 Tailscale 网络访问")
	})
}

func isAllowedRequestHost(host string) bool {
	hostname := strings.TrimSpace(host)
	if parsedHost, _, err := net.SplitHostPort(hostname); err == nil {
		hostname = parsedHost
	}
	hostname = strings.ToLower(strings.TrimSuffix(strings.Trim(hostname, "[]"), "."))
	if hostname == "localhost" {
		return true
	}

	address, err := netip.ParseAddr(hostname)
	if err == nil {
		address = address.Unmap()
		return address.IsLoopback() || tailscaleIPv4.Contains(address) || tailscaleIPv6.Contains(address)
	}
	return strings.HasSuffix(hostname, ".ts.net")
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		writer := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(writer, r)
		s.log.Info("http request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", writer.status,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				s.log.Error("panic recovered", "panic", recovered, "stack", string(debug.Stack()))
				if strings.HasPrefix(r.URL.Path, "/api/") {
					writeError(w, http.StatusInternalServerError, "服务内部错误")
				} else {
					http.Error(w, "internal server error", http.StatusInternalServerError)
				}
			}
		}()
		next.ServeHTTP(w, r)
	})
}
