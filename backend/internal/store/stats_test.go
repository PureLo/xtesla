package store

import "testing"

func TestIncludeRangeOnlyDays(t *testing.T) {
	days := map[string]*CalendarDay{
		"2026-12-02": {
			Date:       "2026-12-02",
			Drives:     2,
			DistanceKM: 18.4,
		},
	}
	rangeByDay := map[string]dailyRangeStats{
		"2026-12-01": {
			ParkedRangeLossKM: 2.6,
		},
		"2026-12-02": {
			DriveRangeLossKM: 4.1,
		},
		"2026-12-03": {},
		"2026-11-30": {
			ParkedRangeLossKM: 1.2,
		},
	}

	includeRangeOnlyDays(days, rangeByDay, "2026-12")

	if got := days["2026-12-01"]; got == nil {
		t.Fatal("expected sentry-only day to be included")
	}
	if days["2026-12-02"].Drives != 2 {
		t.Fatal("expected existing activity day to be preserved")
	}
	if got := days["2026-12-03"]; got != nil {
		t.Fatal("expected a day without range activity to be skipped")
	}
	if got := days["2026-11-30"]; got != nil {
		t.Fatal("expected dates outside the selected month to be skipped")
	}
}
