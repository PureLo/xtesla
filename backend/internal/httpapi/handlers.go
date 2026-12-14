package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"xtesla/internal/store"
)

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if err := s.store.Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"status":   "error",
			"database": "unavailable",
			"time":     time.Now().UTC(),
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":   "ok",
		"database": "ok",
		"time":     time.Now().UTC(),
	})
}

func (s *Server) handleVehicles(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	vehicles, err := s.store.ListVehicles(ctx)
	if err != nil {
		s.internalError(w, "list vehicles", err)
		return
	}
	writeJSON(w, http.StatusOK, vehicles)
}

func (s *Server) handleVehicleStatus(w http.ResponseWriter, r *http.Request) {
	carID, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	status, err := s.store.VehicleStatus(ctx, carID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "车辆不存在")
		return
	}
	if err != nil {
		s.internalError(w, "vehicle status", err)
		return
	}
	if s.statusMQTT != nil {
		snapshot, mqttErr := s.statusMQTT.Snapshot(ctx, carID)
		if mqttErr == nil {
			if snapshot.ClimateOn != nil {
				status.IsClimateOn = snapshot.ClimateOn
				if !*snapshot.ClimateOn {
					status.FanStatus = nil
				}
			}
			status.SentryMode = snapshot.SentryMode
		} else {
			s.log.Debug("mqtt vehicle status unavailable", "car_id", carID, "error", mqttErr)
		}
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleVehicleActivity(w http.ResponseWriter, r *http.Request) {
	carID, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	hours := parseIntQuery(r, "hours", 24, 1, 72)

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	activity, err := s.store.VehicleActivity(ctx, carID, hours)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "车辆不存在")
		return
	}
	if err != nil {
		s.internalError(w, "vehicle activity", err)
		return
	}
	writeJSON(w, http.StatusOK, activity)
}

func (s *Server) handleVehicleBatteryRange(w http.ResponseWriter, r *http.Request) {
	carID, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	startDate := r.URL.Query().Get("start")
	endDate := r.URL.Query().Get("end")
	if startDate == "" || endDate == "" {
		writeError(w, http.StatusBadRequest, "缺少日期范围")
		return
	}
	start, startErr := time.Parse("2006-01-02", startDate)
	end, endErr := time.Parse("2006-01-02", endDate)
	if startErr != nil || endErr != nil {
		writeError(w, http.StatusBadRequest, "日期格式无效")
		return
	}
	if start.After(end) {
		writeError(w, http.StatusBadRequest, "日期范围无效")
		return
	}
	limit := parseIntQuery(r, "limit", 240, 60, 600)
	cacheKey := fmt.Sprintf("%d:%s:%s:%d", carID, startDate, endDate, limit)
	if cached, ok := s.batteryCache.get(cacheKey); ok {
		writeJSON(w, http.StatusOK, cached)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	history, err := s.store.BatteryRangeHistory(
		ctx,
		carID,
		startDate,
		endDate,
		limit,
	)
	if err != nil {
		s.internalError(w, "vehicle battery range", err)
		return
	}
	s.batteryCache.set(cacheKey, history)
	writeJSON(w, http.StatusOK, history)
}

func (s *Server) handleVehicleDrives(w http.ResponseWriter, r *http.Request) {
	carID, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	limit := parseIntQuery(r, "limit", 20, 1, 20)
	offset := parseIntQuery(r, "offset", 0, 0, 100000)
	startDate := r.URL.Query().Get("start")
	endDate := r.URL.Query().Get("end")
	if date := r.URL.Query().Get("date"); date != "" {
		startDate = date
		endDate = date
	}
	startDate, endDate = s.boundedHistoryRange(startDate, endDate)
	if startDate != "" {
		if _, err := time.Parse("2006-01-02", startDate); err != nil {
			writeError(w, http.StatusBadRequest, "日期格式无效")
			return
		}
	}
	if endDate != "" {
		if _, err := time.Parse("2006-01-02", endDate); err != nil {
			writeError(w, http.StatusBadRequest, "日期格式无效")
			return
		}
	}
	if startDate != "" && endDate != "" && startDate > endDate {
		writeError(w, http.StatusBadRequest, "开始日期不能晚于结束日期")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	page, err := s.store.ListDrives(
		ctx,
		carID,
		startDate,
		endDate,
		limit,
		offset,
	)
	if err != nil {
		s.internalError(w, "list drives", err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) handleDrive(w http.ResponseWriter, r *http.Request) {
	driveID, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	detail, err := s.store.DriveByID(ctx, driveID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "行程不存在")
		return
	}
	if err != nil {
		s.internalError(w, "drive detail", err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleVehicleStats(w http.ResponseWriter, r *http.Request) {
	carID, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	months := parseIntQuery(r, "months", 6, 1, 24)

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	stats, err := s.store.MonthlyStats(ctx, carID, months)
	if err != nil {
		s.internalError(w, "vehicle stats", err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (s *Server) handleVehicleCalendar(w http.ResponseWriter, r *http.Request) {
	carID, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	year := parseIntQuery(r, "year", 0, 0, 9999)
	month := parseIntQuery(r, "month", 0, 0, 12)
	cacheKey := fmt.Sprintf("%d:%d:%d", carID, year, month)
	if cached, ok := s.calendarCache.get(cacheKey); ok {
		writeJSON(w, http.StatusOK, cached)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	stats, err := s.store.CalendarStats(ctx, carID, year, month)
	if err != nil {
		s.internalError(w, "vehicle calendar", err)
		return
	}
	s.calendarCache.set(cacheKey, stats)
	writeJSON(w, http.StatusOK, stats)
}

func (s *Server) handleVehicleTracks(w http.ResponseWriter, r *http.Request) {
	carID, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	startDate := r.URL.Query().Get("start")
	endDate := r.URL.Query().Get("end")
	if date := r.URL.Query().Get("date"); date != "" {
		startDate = date
		endDate = date
	}
	if startDate == "" || endDate == "" {
		writeError(w, http.StatusBadRequest, "缺少日期范围")
		return
	}
	start, err := time.Parse("2006-01-02", startDate)
	if err != nil {
		writeError(w, http.StatusBadRequest, "日期格式无效")
		return
	}
	end, err := time.Parse("2006-01-02", endDate)
	if err != nil || start.After(end) {
		writeError(w, http.StatusBadRequest, "日期范围无效")
		return
	}
	cacheKey := fmt.Sprintf("%d:%s:%s", carID, startDate, endDate)
	if cached, ok := s.tracksCache.get(cacheKey); ok {
		writeJSON(w, http.StatusOK, cached)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()

	tracks, err := s.store.Tracks(ctx, carID, startDate, endDate, 80, 64)
	if err != nil {
		s.internalError(w, "vehicle tracks", err)
		return
	}
	s.tracksCache.set(cacheKey, tracks)
	writeJSON(w, http.StatusOK, tracks)
}

func (s *Server) handleVehicleSentry(w http.ResponseWriter, r *http.Request) {
	carID, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	days := parseIntQuery(r, "days", 7, 0, 3650)
	limit := parseIntQuery(r, "limit", 30, 1, 100)
	offset := parseIntQuery(r, "offset", 0, 0, 100000)
	startDate := r.URL.Query().Get("start")
	endDate := r.URL.Query().Get("end")
	if startDate != "" || endDate != "" {
		if startDate == "" || endDate == "" {
			writeError(w, http.StatusBadRequest, "缺少日期范围")
			return
		}
		start, startErr := time.Parse("2006-01-02", startDate)
		end, endErr := time.Parse("2006-01-02", endDate)
		if startErr != nil || endErr != nil || start.After(end) {
			writeError(w, http.StatusBadRequest, "日期范围无效")
			return
		}
		days = 0
	}

	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	if _, err := s.store.GetVehicle(ctx, carID); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "车辆不存在")
		return
	} else if err != nil {
		s.internalError(w, "vehicle sentry", err)
		return
	}

	page, err := s.sentry.PageRange(
		ctx,
		days,
		startDate,
		endDate,
		limit,
		offset,
	)
	if err != nil {
		s.internalError(w, "vehicle sentry", err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) handleVehicleSentryAlert(w http.ResponseWriter, r *http.Request) {
	carID, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	if _, err := s.store.GetVehicle(ctx, carID); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "车辆不存在")
		return
	} else if err != nil {
		s.internalError(w, "vehicle sentry alert", err)
		return
	}

	lastDriveEnd, err := s.store.LastDriveEnd(ctx, carID)
	if err != nil {
		s.internalError(w, "vehicle last drive", err)
		return
	}
	if lastDriveEnd == nil {
		writeJSON(w, http.StatusOK, store.SentryAlert{
			Available: false,
			Reason:    "暂无已完成的行程",
		})
		return
	}

	alert, err := s.sentry.AlertAfter(ctx, *lastDriveEnd)
	if err != nil {
		s.internalError(w, "vehicle sentry alert", err)
		return
	}
	writeJSON(w, http.StatusOK, alert)
}

func (s *Server) handleVehicleCharges(w http.ResponseWriter, r *http.Request) {
	carID, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	limit := parseIntQuery(r, "limit", 20, 1, 50)
	offset := parseIntQuery(r, "offset", 0, 0, 100000)
	startDate := r.URL.Query().Get("start")
	endDate := r.URL.Query().Get("end")
	if date := r.URL.Query().Get("date"); date != "" {
		startDate = date
		endDate = date
	}
	startDate, endDate = s.boundedHistoryRange(startDate, endDate)
	if startDate != "" {
		if _, err := time.Parse("2006-01-02", startDate); err != nil {
			writeError(w, http.StatusBadRequest, "日期格式无效")
			return
		}
	}
	if endDate != "" {
		if _, err := time.Parse("2006-01-02", endDate); err != nil {
			writeError(w, http.StatusBadRequest, "日期格式无效")
			return
		}
	}
	if startDate != "" && endDate != "" && startDate > endDate {
		writeError(w, http.StatusBadRequest, "开始日期不能晚于结束日期")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	page, err := s.store.ListCharges(
		ctx,
		carID,
		startDate,
		endDate,
		limit,
		offset,
	)
	if err != nil {
		s.internalError(w, "list charges", err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) handleVehicleChargeMap(w http.ResponseWriter, r *http.Request) {
	carID, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	startDate := r.URL.Query().Get("start")
	endDate := r.URL.Query().Get("end")
	startDate, endDate = s.boundedHistoryRange(startDate, endDate)
	if startDate != "" {
		if _, err := time.Parse("2006-01-02", startDate); err != nil {
			writeError(w, http.StatusBadRequest, "日期格式无效")
			return
		}
	}
	if endDate != "" {
		if _, err := time.Parse("2006-01-02", endDate); err != nil {
			writeError(w, http.StatusBadRequest, "日期格式无效")
			return
		}
	}
	if startDate != "" && endDate != "" && startDate > endDate {
		writeError(w, http.StatusBadRequest, "开始日期不能晚于结束日期")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	chargeMap, err := s.store.ChargeMap(ctx, carID, startDate, endDate)
	if err != nil {
		s.internalError(w, "charge map", err)
		return
	}
	writeJSON(w, http.StatusOK, chargeMap)
}

func (s *Server) handleCharge(w http.ResponseWriter, r *http.Request) {
	chargeID, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	detail, err := s.store.ChargeByID(ctx, chargeID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "充电记录不存在")
		return
	}
	if err != nil {
		s.internalError(w, "charge detail", err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) internalError(w http.ResponseWriter, operation string, err error) {
	s.log.Error("request failed", "operation", operation, "error", err)
	writeError(w, http.StatusInternalServerError, "服务内部错误")
}

func (s *Server) boundedHistoryRange(startDate, endDate string) (string, string) {
	const maxHistoryYears = 10
	now := time.Now()
	if s.cfg.Location != nil {
		now = now.In(s.cfg.Location)
	}
	if startDate == "" {
		startDate = now.AddDate(-maxHistoryYears, 0, 0).Format("2006-01-02")
	}
	if endDate == "" {
		endDate = now.Format("2006-01-02")
	}
	return startDate, endDate
}

func parseID(w http.ResponseWriter, value string) (int, bool) {
	id, err := strconv.Atoi(value)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "无效的 ID")
		return 0, false
	}
	return id, true
}

func parseIntQuery(r *http.Request, key string, fallback, minValue, maxValue int) int {
	value := r.URL.Query().Get(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	if parsed < minValue {
		return minValue
	}
	if parsed > maxValue {
		return maxValue
	}
	return parsed
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	body, err := json.Marshal(value)
	if err != nil {
		status = http.StatusInternalServerError
		body = []byte(`{"error":"响应编码失败"}`)
	}
	body = append(body, '\n')
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
