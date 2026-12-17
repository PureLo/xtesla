package store

import (
	"math"
	"testing"
)

func TestEnergyFromRange(t *testing.T) {
	if got := energyFromRange(0, 0.13); got != 0 {
		t.Fatalf("energyFromRange(0, 0.13) = %v, want 0", got)
	}
	if got := energyFromRange(20, 0); got != 0 {
		t.Fatalf("energyFromRange(20, 0) = %v, want 0", got)
	}
	if got := energyFromRange(20, 0.13); math.Abs(got-2.6) > 1e-9 {
		t.Fatalf("energyFromRange(20, 0.13) = %v, want 2.6", got)
	}
}

func TestAverageEnergyConsumption(t *testing.T) {
	if got := averageEnergyConsumption(0, 10); got != nil {
		t.Fatalf("averageEnergyConsumption(0, 10) = %v, want nil", *got)
	}
	if got := averageEnergyConsumption(2, 0); got != nil {
		t.Fatalf("averageEnergyConsumption() = %v, want nil", *got)
	}

	value := averageEnergyConsumption(3.7, 26)
	if value == nil {
		t.Fatal("averageEnergyConsumption() = nil, want 14.23")
	}
	if *value < 14.23 || *value > 14.24 {
		t.Fatalf("averageEnergyConsumption() = %v, want 14.23", *value)
	}
}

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
