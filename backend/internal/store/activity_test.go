package store

import (
	"testing"
	"time"
)

func TestBuildVehicleActivity(t *testing.T) {
	start := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	intervals := []activityInterval{
		{
			kind:  "drive",
			start: start.Add(2 * time.Hour),
			end:   start.Add(3 * time.Hour),
		},
		{
			kind:  "charge",
			start: start.Add(5 * time.Hour),
			end:   start.Add(6 * time.Hour),
		},
	}

	activity := buildVehicleActivity(intervals, start, end)

	if activity.DurationSeconds != int64((24 * time.Hour).Seconds()) {
		t.Fatalf("duration = %d, want 86400", activity.DurationSeconds)
	}
	if activity.DrivingSeconds != int64(time.Hour.Seconds()) {
		t.Fatalf("driving = %d, want 3600", activity.DrivingSeconds)
	}
	if activity.ChargingSeconds != int64(time.Hour.Seconds()) {
		t.Fatalf("charging = %d, want 3600", activity.ChargingSeconds)
	}
	if activity.ParkedSeconds != int64((22 * time.Hour).Seconds()) {
		t.Fatalf("parked = %d, want 79200", activity.ParkedSeconds)
	}
	if len(activity.Segments) != 5 {
		t.Fatalf("segments = %d, want 5", len(activity.Segments))
	}
	wantKinds := []string{"park", "drive", "park", "charge", "park"}
	for index, want := range wantKinds {
		if got := activity.Segments[index].Kind; got != want {
			t.Fatalf("segment %d kind = %q, want %q", index, got, want)
		}
	}
}

func TestBuildVehicleActivityClipsAndMerges(t *testing.T) {
	start := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	end := start.Add(4 * time.Hour)
	intervals := []activityInterval{
		{
			kind:  "drive",
			start: start.Add(-time.Hour),
			end:   start.Add(time.Hour),
		},
		{
			kind:  "drive",
			start: start.Add(time.Hour),
			end:   start.Add(5 * time.Hour),
		},
	}

	activity := buildVehicleActivity(intervals, start, end)

	if activity.DrivingSeconds != int64((4 * time.Hour).Seconds()) {
		t.Fatalf("driving = %d, want 14400", activity.DrivingSeconds)
	}
	if activity.ParkedSeconds != 0 {
		t.Fatalf("parked = %d, want 0", activity.ParkedSeconds)
	}
	if len(activity.Segments) != 1 {
		t.Fatalf("segments = %d, want 1", len(activity.Segments))
	}
	if !activity.Segments[0].StartDate.Equal(start) ||
		!activity.Segments[0].EndDate.Equal(end) {
		t.Fatal("expected the merged segment to be clipped to the window")
	}
}
