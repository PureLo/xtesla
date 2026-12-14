package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

func TestSentryReaderUnavailable(t *testing.T) {
	reader := NewSentryReader("", time.UTC)
	page, err := reader.Page(context.Background(), 30, 30, 0)
	if err != nil {
		t.Fatal(err)
	}
	if page.Available {
		t.Fatal("expected sentry page to be unavailable without a data source")
	}
	if page.Reason == "" {
		t.Fatal("expected an unavailable reason")
	}
}

func TestGroupSentryTriggers(t *testing.T) {
	loc := time.FixedZone("CST", 8*60*60)
	at := func(hour, minute int) time.Time {
		return time.Date(2026, 12, 8, hour, minute, 0, 0, loc)
	}

	events := groupSentryTriggers([]sentryTrigger{
		{ID: 1, At: at(10, 0), Address: "地点 A"},
		{ID: 2, At: at(10, 5), Address: "地点 A"},
		{ID: 3, At: at(10, 50), Address: "地点 A"},
		{ID: 4, At: at(10, 55), Address: "地点 B"},
		{ID: 5, At: at(11, 10), Address: "地点 B"},
	})

	if len(events) != 3 {
		t.Fatalf("groupSentryTriggers() returned %d events, want 3", len(events))
	}
	if events[0].TriggerCount != 2 || events[0].DurationMin != 5 {
		t.Fatalf("unexpected first event: %+v", events[0])
	}
	if events[1].TriggerCount != 1 || events[1].DurationMin != 0 {
		t.Fatalf("unexpected second event: %+v", events[1])
	}
	if events[2].TriggerCount != 2 || events[2].DurationMin != 15 {
		t.Fatalf("unexpected third event: %+v", events[2])
	}
}

func TestSummarizeSentryTriggers(t *testing.T) {
	loc := time.FixedZone("CST", 8*60*60)
	triggers := []sentryTrigger{
		{At: time.Date(2026, 12, 8, 8, 0, 0, 0, loc), Address: "地点 A"},
		{At: time.Date(2026, 12, 8, 9, 0, 0, 0, loc), Address: "地点 A"},
		{At: time.Date(2026, 12, 9, 10, 0, 0, 0, loc), Address: "地点 B"},
	}

	summary := summarizeSentryTriggers(triggers)
	if summary.Triggers != 3 {
		t.Fatalf("Triggers = %d, want 3", summary.Triggers)
	}
	if summary.ActiveDays != 2 {
		t.Fatalf("ActiveDays = %d, want 2", summary.ActiveDays)
	}
	if summary.Locations != 2 {
		t.Fatalf("Locations = %d, want 2", summary.Locations)
	}
	if summary.FirstTriggerAt == nil || summary.LastTriggerAt == nil {
		t.Fatal("expected first and last trigger times")
	}
}

func TestFilterSentryTriggersUsesLocalDays(t *testing.T) {
	loc := time.FixedZone("CST", 8*60*60)
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, loc)
	triggers := []sentryTrigger{
		{At: time.Date(2026, 12, 2, 23, 59, 59, 0, loc)},
		{At: time.Date(2026, 12, 3, 0, 0, 0, 0, loc)},
	}

	filtered := filterSentryTriggers(triggers, 7, now, loc)
	if len(filtered) != 1 {
		t.Fatalf("filterSentryTriggers() returned %d triggers, want 1", len(filtered))
	}
	if got := filtered[0].At.Day(); got != 3 {
		t.Fatalf("filtered trigger day = %d, want 3", got)
	}
}

func TestFilterSentryTriggersByCustomRange(t *testing.T) {
	loc := time.FixedZone("CST", 8*60*60)
	triggers := []sentryTrigger{
		{At: time.Date(2026, 12, 1, 23, 59, 59, 0, loc)},
		{At: time.Date(2026, 12, 2, 0, 0, 0, 0, loc)},
		{At: time.Date(2026, 12, 4, 23, 59, 59, 0, loc)},
		{At: time.Date(2026, 12, 5, 0, 0, 0, 0, loc)},
	}

	start, end, err := sentryTriggerRange(
		0,
		"2026-12-02",
		"2026-12-04",
		time.Date(2026, 12, 9, 12, 0, 0, 0, loc),
		loc,
	)
	if err != nil {
		t.Fatal(err)
	}
	filtered := filterSentryTriggersByRange(triggers, start, end)
	if len(filtered) != 2 {
		t.Fatalf("filtered trigger count = %d, want 2", len(filtered))
	}
	if got := filtered[0].At.Day(); got != 2 {
		t.Fatalf("first filtered day = %d, want 2", got)
	}
	if got := filtered[1].At.Day(); got != 4 {
		t.Fatalf("second filtered day = %d, want 4", got)
	}
}

func TestSentryTriggerRangeRejectsReversedDates(t *testing.T) {
	loc := time.FixedZone("CST", 8*60*60)
	_, _, err := sentryTriggerRange(
		0,
		"2026-12-09",
		"2026-12-02",
		time.Now(),
		loc,
	)
	if err == nil {
		t.Fatal("expected reversed dates to fail")
	}
}

func TestParseSentryTimeConvertsUTC(t *testing.T) {
	loc := time.FixedZone("CST", 8*60*60)
	parsed, err := parseSentryTime("2026-12-08 04:15:22", loc)
	if err != nil {
		t.Fatal(err)
	}
	if got := parsed.Format("15:04"); got != "12:15" {
		t.Fatalf("parsed time = %s, want 12:15", got)
	}
}

func TestSentryAlertAfterLastDrive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		CREATE TABLE sentry_logs (
			id INTEGER PRIMARY KEY,
			timestamp TEXT NOT NULL,
			address TEXT
		)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		INSERT INTO sentry_logs (id, timestamp, address) VALUES
			(1, '2026-12-08 09:00:00', '地点 A'),
			(2, '2026-12-08 10:00:00', '地点 A'),
			(3, '2026-12-08 10:05:00', '地点 A'),
			(4, '2026-12-08 11:00:00', '地点 B')`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	reader := NewSentryReader(path, time.UTC)
	reader.Warm(context.Background())
	after := time.Date(2026, 12, 8, 9, 30, 0, 0, time.UTC)
	alert, err := reader.AlertAfter(context.Background(), after)
	if err != nil {
		t.Fatal(err)
	}
	if !alert.Available {
		t.Fatal("expected sentry alert to be available")
	}
	if alert.TriggerCount != 3 {
		t.Fatalf("TriggerCount = %d, want 3", alert.TriggerCount)
	}
	if alert.EventCount != 2 {
		t.Fatalf("EventCount = %d, want 2", alert.EventCount)
	}
	if alert.LatestAt == nil || !alert.LatestAt.Equal(time.Date(2026, 12, 8, 11, 0, 0, 0, time.UTC)) {
		t.Fatalf("unexpected LatestAt: %v", alert.LatestAt)
	}
}
