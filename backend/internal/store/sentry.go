package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

const sentrySessionGap = 30 * time.Minute

var errSentryTableMissing = errors.New("sentry table missing")

type SentryDay struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
}

type SentrySummary struct {
	Triggers       int        `json:"triggers"`
	Sessions       int        `json:"sessions"`
	ActiveDays     int        `json:"active_days"`
	Locations      int        `json:"locations"`
	FirstTriggerAt *time.Time `json:"first_trigger_at"`
	LastTriggerAt  *time.Time `json:"last_trigger_at"`
}

type SentryEvent struct {
	ID           int       `json:"id"`
	StartAt      time.Time `json:"start_at"`
	EndAt        time.Time `json:"end_at"`
	DurationMin  int       `json:"duration_min"`
	TriggerCount int       `json:"trigger_count"`
	Address      string    `json:"address"`
}

type SentryPage struct {
	Available  bool          `json:"available"`
	Reason     string        `json:"reason,omitempty"`
	Refreshing bool          `json:"refreshing,omitempty"`
	Days       int           `json:"days"`
	Summary    SentrySummary `json:"summary"`
	Trend      []SentryDay   `json:"trend"`
	Events     []SentryEvent `json:"events"`
	Total      int           `json:"total"`
	Limit      int           `json:"limit"`
	Offset     int           `json:"offset"`
	HasMore    bool          `json:"has_more"`
}

type SentryAlert struct {
	Available    bool       `json:"available"`
	Reason       string     `json:"reason,omitempty"`
	Refreshing   bool       `json:"refreshing,omitempty"`
	EventCount   int        `json:"event_count"`
	TriggerCount int        `json:"trigger_count"`
	LatestAt     *time.Time `json:"latest_at"`
	LastDriveEnd *time.Time `json:"last_drive_end"`
}

type sentryTrigger struct {
	ID      int
	At      time.Time
	Address string
}

type SentryReader struct {
	path              string
	loc               *time.Location
	cacheMu           sync.Mutex
	cacheKey          string
	cacheResult       []sentryTrigger
	cacheRefreshing   bool
	cacheRetryAt      time.Time
	cacheMissingTable bool
}

func NewSentryReader(path string, loc *time.Location) *SentryReader {
	if loc == nil {
		loc = time.Local
	}
	return &SentryReader{
		path: strings.TrimSpace(path),
		loc:  loc,
	}
}

func (r *SentryReader) Page(ctx context.Context, days, limit, offset int) (SentryPage, error) {
	return r.PageRange(ctx, days, "", "", limit, offset)
}

func (r *SentryReader) PageRange(
	ctx context.Context,
	days int,
	startDate string,
	endDate string,
	limit int,
	offset int,
) (SentryPage, error) {
	if limit <= 0 {
		limit = 30
	}
	if offset < 0 {
		offset = 0
	}

	page := SentryPage{
		Available: true,
		Days:      days,
		Trend:     make([]SentryDay, 0),
		Events:    make([]SentryEvent, 0),
		Limit:     limit,
		Offset:    offset,
	}
	path, reason := r.databasePath()
	if path == "" {
		return unavailableSentryPage(page, reason), nil
	}

	triggers, refreshing, err := r.readTriggers(ctx, path)
	if errors.Is(err, errSentryTableMissing) {
		return unavailableSentryPage(page, "哨兵记录表 sentry_logs 不存在"), nil
	}
	if err != nil {
		return SentryPage{}, err
	}
	page.Refreshing = refreshing

	now := time.Now().In(r.loc)
	start, end, err := sentryTriggerRange(days, startDate, endDate, now, r.loc)
	if err != nil {
		return SentryPage{}, err
	}
	filtered := filterSentryTriggersByRange(triggers, start, end)
	sessions := groupSentryTriggers(filtered)
	sort.SliceStable(sessions, func(i, j int) bool {
		return sessions[i].StartAt.After(sessions[j].StartAt)
	})

	summary := summarizeSentryTriggers(filtered)
	summary.Sessions = len(sessions)
	page.Summary = summary
	if start.IsZero() || end.IsZero() {
		page.Trend = buildSentryTrend(triggers, days, now, r.loc)
	} else {
		page.Trend = buildSentryTrendRange(triggers, start, end)
	}
	page.Total = len(sessions)
	if offset > len(sessions) {
		offset = len(sessions)
		page.Offset = offset
	}
	endIndex := offset + limit
	if endIndex > len(sessions) {
		endIndex = len(sessions)
	}
	page.Events = append(page.Events, sessions[offset:endIndex]...)
	page.HasMore = endIndex < len(sessions)
	return page, nil
}

func (r *SentryReader) AlertAfter(ctx context.Context, after time.Time) (SentryAlert, error) {
	path, reason := r.databasePath()
	if path == "" {
		return SentryAlert{Available: false, Reason: reason}, nil
	}

	triggers, refreshing, err := r.readTriggers(ctx, path)
	if errors.Is(err, errSentryTableMissing) {
		return SentryAlert{
			Available: false,
			Reason:    "哨兵记录表 sentry_logs 不存在",
		}, nil
	}
	if err != nil {
		return SentryAlert{}, err
	}
	if refreshing && len(triggers) == 0 {
		return SentryAlert{
			Available:  false,
			Reason:     "正在读取哨兵记录",
			Refreshing: true,
		}, nil
	}

	filtered := make([]sentryTrigger, 0, len(triggers))
	for _, trigger := range triggers {
		if trigger.At.After(after) {
			filtered = append(filtered, trigger)
		}
	}
	events := groupSentryTriggers(filtered)
	alert := SentryAlert{
		Available:    true,
		Refreshing:   refreshing,
		EventCount:   len(events),
		TriggerCount: len(filtered),
		LastDriveEnd: &after,
	}
	if len(filtered) > 0 {
		latest := filtered[len(filtered)-1].At
		alert.LatestAt = &latest
	}
	return alert, nil
}

func (r *SentryReader) databasePath() (string, string) {
	if r.path == "" {
		return "", "未配置哨兵数据源"
	}
	path := r.path
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		path = filepath.Join(path, "data.db")
	}
	if info, err := os.Stat(path); err != nil || info.IsDir() {
		return "", "未找到微信版 TeslaMate 的 data.db"
	}
	return path, ""
}

func unavailableSentryPage(page SentryPage, reason string) SentryPage {
	page.Available = false
	page.Reason = reason
	return page
}

func (r *SentryReader) readTriggers(
	ctx context.Context,
	path string,
) ([]sentryTrigger, bool, error) {
	cacheKey, err := sentryFileFingerprint(path)
	if err != nil {
		return nil, false, err
	}

	r.cacheMu.Lock()
	if r.cacheKey == cacheKey {
		if r.cacheMissingTable {
			r.cacheMu.Unlock()
			return nil, false, errSentryTableMissing
		}
		if r.cacheResult != nil {
			triggers := r.cacheResult
			refreshing := r.cacheRefreshing
			r.cacheMu.Unlock()
			return triggers, refreshing, nil
		}
	}
	hasCachedResult := r.cacheResult != nil
	retryAt := r.cacheRetryAt
	r.cacheMu.Unlock()

	if !hasCachedResult && time.Now().Before(retryAt) {
		return nil, true, nil
	}
	r.startRefresh(path, cacheKey)

	r.cacheMu.Lock()
	triggers := r.cacheResult
	refreshing := r.cacheRefreshing
	missingTable := r.cacheMissingTable && r.cacheKey == cacheKey
	r.cacheMu.Unlock()
	if missingTable {
		return nil, refreshing, errSentryTableMissing
	}
	return triggers, refreshing, nil
}

// Warm performs a bounded refresh for startup preheating. Callers should run it
// outside the HTTP request path.
func (r *SentryReader) Warm(ctx context.Context) {
	path, _ := r.databasePath()
	if path == "" {
		return
	}
	cacheKey, err := sentryFileFingerprint(path)
	if err != nil {
		return
	}
	r.cacheMu.Lock()
	if r.cacheRefreshing {
		r.cacheMu.Unlock()
		return
	}
	r.cacheRefreshing = true
	r.cacheMu.Unlock()
	r.refreshNow(ctx, path, cacheKey)
}

func (r *SentryReader) startRefresh(path, cacheKey string) {
	r.cacheMu.Lock()
	if r.cacheRefreshing || time.Now().Before(r.cacheRetryAt) {
		r.cacheMu.Unlock()
		return
	}
	r.cacheRefreshing = true
	r.cacheMu.Unlock()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		r.refreshNow(ctx, path, cacheKey)
	}()
}

func (r *SentryReader) refreshNow(ctx context.Context, path, cacheKey string) {
	triggers, err := r.loadTriggers(ctx, path)

	r.cacheMu.Lock()
	defer r.cacheMu.Unlock()
	r.cacheRefreshing = false
	if errors.Is(err, errSentryTableMissing) {
		r.cacheKey = cacheKey
		r.cacheResult = []sentryTrigger{}
		r.cacheMissingTable = true
		r.cacheRetryAt = time.Time{}
		return
	}
	if err != nil {
		r.cacheRetryAt = time.Now().Add(30 * time.Second)
		return
	}
	r.cacheKey = cacheKey
	r.cacheResult = triggers
	r.cacheMissingTable = false
	r.cacheRetryAt = time.Time{}
}

func (r *SentryReader) loadTriggers(
	ctx context.Context,
	path string,
) ([]sentryTrigger, error) {
	tempDir, err := os.MkdirTemp("", "xtesla-sentry-")
	if err != nil {
		return nil, fmt.Errorf("create sentry temp dir: %w", err)
	}
	defer os.RemoveAll(tempDir)

	dbPath := filepath.Join(tempDir, "data.db")
	if err := copySentryDatabase(path, dbPath); err != nil {
		return nil, err
	}

	db, err := sql.Open("sqlite", sentryReadOnlyDSN(dbPath))
	if err != nil {
		return nil, fmt.Errorf("open sentry database: %w", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	rows, err := db.QueryContext(ctx, `
		SELECT id, timestamp, coalesce(address, '')
		FROM sentry_logs
		ORDER BY timestamp ASC, id ASC`)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "no such table") {
			return nil, errSentryTableMissing
		}
		return nil, fmt.Errorf("query sentry logs: %w", err)
	}
	defer rows.Close()

	triggers := make([]sentryTrigger, 0, 256)
	for rows.Next() {
		var (
			id      int
			rawTime string
			address string
		)
		if err := rows.Scan(&id, &rawTime, &address); err != nil {
			return nil, fmt.Errorf("scan sentry log: %w", err)
		}
		triggerTime, err := parseSentryTime(rawTime, r.loc)
		if err != nil {
			return nil, fmt.Errorf("parse sentry timestamp %q: %w", rawTime, err)
		}
		triggers = append(triggers, sentryTrigger{
			ID:      id,
			At:      triggerTime,
			Address: normalizeSentryAddress(address),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate sentry logs: %w", err)
	}
	return triggers, nil
}

func sentryFileFingerprint(path string) (string, error) {
	var (
		latest time.Time
		total  int64
	)
	for _, suffix := range []string{"", "-wal", "-shm"} {
		info, err := os.Stat(path + suffix)
		if errors.Is(err, os.ErrNotExist) && suffix != "" {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("stat sentry database: %w", err)
		}
		if info.ModTime().After(latest) {
			latest = info.ModTime()
		}
		total += info.Size()
	}
	return fmt.Sprintf("%d:%d", latest.UnixNano(), total), nil
}

func copySentryDatabase(source, target string) error {
	for _, suffix := range []string{"", "-wal", "-shm"} {
		err := copySentryFile(source+suffix, target+suffix)
		if errors.Is(err, os.ErrNotExist) && suffix != "" {
			continue
		}
		if err != nil {
			return fmt.Errorf("copy sentry database: %w", err)
		}
	}
	return nil
}

func copySentryFile(source, target string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func sentryReadOnlyDSN(path string) string {
	value := &url.URL{Scheme: "file", Path: path}
	query := value.Query()
	query.Set("mode", "ro")
	query.Set("_pragma", "busy_timeout(2000)")
	value.RawQuery = query.Encode()
	return value.String()
}

func parseSentryTime(raw string, loc *time.Location) (time.Time, error) {
	value := strings.TrimSpace(raw)
	for _, layout := range []string{
		"2006-01-02 15:04:05",
		"2006-01-02 15:04:05.999999999",
		time.RFC3339Nano,
	} {
		parsed, err := time.ParseInLocation(layout, value, time.UTC)
		if err == nil {
			return parsed.In(loc), nil
		}
	}
	return time.Time{}, errors.New("unsupported timestamp format")
}

func normalizeSentryAddress(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func filterSentryTriggers(triggers []sentryTrigger, days int, now time.Time, loc *time.Location) []sentryTrigger {
	if days <= 0 {
		return triggers
	}
	start := startOfSentryDay(now.AddDate(0, 0, -(days-1)), loc)
	end := startOfSentryDay(now, loc).AddDate(0, 0, 1)
	return filterSentryTriggersByRange(triggers, start, end)
}

func filterSentryTriggersByRange(triggers []sentryTrigger, start, end time.Time) []sentryTrigger {
	if start.IsZero() && end.IsZero() {
		return triggers
	}
	filtered := make([]sentryTrigger, 0, len(triggers))
	for _, trigger := range triggers {
		if !start.IsZero() && trigger.At.Before(start) {
			continue
		}
		if !end.IsZero() && !trigger.At.Before(end) {
			continue
		}
		filtered = append(filtered, trigger)
	}
	return filtered
}

func groupSentryTriggers(triggers []sentryTrigger) []SentryEvent {
	events := make([]SentryEvent, 0, len(triggers))
	for _, trigger := range triggers {
		if len(events) > 0 {
			last := &events[len(events)-1]
			if last.Address == trigger.Address &&
				trigger.At.Sub(last.EndAt) <= sentrySessionGap {
				last.EndAt = trigger.At
				last.TriggerCount++
				last.DurationMin = int(math.Round(last.EndAt.Sub(last.StartAt).Minutes()))
				last.ID = trigger.ID
				continue
			}
		}
		events = append(events, SentryEvent{
			ID:           trigger.ID,
			StartAt:      trigger.At,
			EndAt:        trigger.At,
			TriggerCount: 1,
			Address:      trigger.Address,
		})
	}
	for index := range events {
		if events[index].Address == "" {
			events[index].Address = "未知地点"
		}
	}
	return events
}

func summarizeSentryTriggers(triggers []sentryTrigger) SentrySummary {
	summary := SentrySummary{}
	days := make(map[string]struct{})
	locations := make(map[string]struct{})
	for _, trigger := range triggers {
		summary.Triggers++
		days[trigger.At.Format("2006-01-02")] = struct{}{}
		if trigger.Address != "" {
			locations[trigger.Address] = struct{}{}
		}
		value := trigger.At
		if summary.FirstTriggerAt == nil || value.Before(*summary.FirstTriggerAt) {
			summary.FirstTriggerAt = &value
		}
		if summary.LastTriggerAt == nil || value.After(*summary.LastTriggerAt) {
			summary.LastTriggerAt = &value
		}
	}
	summary.ActiveDays = len(days)
	summary.Locations = len(locations)
	return summary
}

func buildSentryTrend(triggers []sentryTrigger, days int, now time.Time, loc *time.Location) []SentryDay {
	count := 14
	if days > 0 && days < count {
		count = days
	}
	start := startOfSentryDay(now.AddDate(0, 0, -(count-1)), loc)
	end := startOfSentryDay(now, loc).AddDate(0, 0, 1)

	counts := make(map[string]int)
	for _, trigger := range triggers {
		if trigger.At.Before(start) || !trigger.At.Before(end) {
			continue
		}
		counts[trigger.At.Format("2006-01-02")]++
	}

	trend := make([]SentryDay, 0, count)
	for index := 0; index < count; index++ {
		date := start.AddDate(0, 0, index)
		key := date.Format("2006-01-02")
		trend = append(trend, SentryDay{Date: key, Count: counts[key]})
	}
	return trend
}

func buildSentryTrendRange(
	triggers []sentryTrigger,
	start time.Time,
	end time.Time,
) []SentryDay {
	const maxDays = 90

	startDay := startOfSentryDay(start, start.Location())
	endDay := end
	count := int(endDay.Sub(startDay).Hours() / 24)
	if count <= 0 {
		return make([]SentryDay, 0)
	}
	if count > maxDays {
		startDay = endDay.AddDate(0, 0, -maxDays)
		count = maxDays
	}

	counts := make(map[string]int)
	for _, trigger := range triggers {
		if trigger.At.Before(startDay) || !trigger.At.Before(endDay) {
			continue
		}
		counts[trigger.At.Format("2006-01-02")]++
	}

	trend := make([]SentryDay, 0, count)
	for index := 0; index < count; index++ {
		date := startDay.AddDate(0, 0, index)
		key := date.Format("2006-01-02")
		trend = append(trend, SentryDay{Date: key, Count: counts[key]})
	}
	return trend
}

func sentryTriggerRange(
	days int,
	startDate string,
	endDate string,
	now time.Time,
	loc *time.Location,
) (time.Time, time.Time, error) {
	if startDate != "" || endDate != "" {
		if startDate == "" || endDate == "" {
			return time.Time{}, time.Time{}, fmt.Errorf("missing sentry date range")
		}
		start, err := time.ParseInLocation("2006-01-02", startDate, loc)
		if err != nil {
			return time.Time{}, time.Time{}, fmt.Errorf("parse sentry start date: %w", err)
		}
		end, err := time.ParseInLocation("2006-01-02", endDate, loc)
		if err != nil {
			return time.Time{}, time.Time{}, fmt.Errorf("parse sentry end date: %w", err)
		}
		if start.After(end) {
			return time.Time{}, time.Time{}, fmt.Errorf("sentry start date after end date")
		}
		return start, end.AddDate(0, 0, 1), nil
	}
	if days <= 0 {
		return time.Time{}, time.Time{}, nil
	}
	return startOfSentryDay(now.AddDate(0, 0, -(days-1)), loc),
		startOfSentryDay(now, loc).AddDate(0, 0, 1),
		nil
}

func startOfSentryDay(value time.Time, loc *time.Location) time.Time {
	local := value.In(loc)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
}
