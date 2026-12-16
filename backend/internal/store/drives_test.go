package store

import "testing"

func TestDriveRangeLoss(t *testing.T) {
	value := func(input float64) *float64 { return &input }

	if got := driveRangeLoss(nil, value(100)); got != nil {
		t.Fatalf("driveRangeLoss() = %v, want nil", *got)
	}
	if got := driveRangeLoss(value(100), nil); got != nil {
		t.Fatalf("driveRangeLoss() = %v, want nil", *got)
	}
	if got := driveRangeLoss(value(100), value(84)); got == nil || *got != 16 {
		t.Fatalf("driveRangeLoss() = %v, want 16", got)
	}
	if got := driveRangeLoss(value(84), value(100)); got == nil || *got != 0 {
		t.Fatalf("driveRangeLoss() = %v, want 0", got)
	}
}

func TestDriveAvgConsumption(t *testing.T) {
	value := func(input float64) *float64 { return &input }

	if got := driveAvgConsumption(nil, value(10)); got != nil {
		t.Fatalf("driveAvgConsumption() = %v, want nil", *got)
	}
	if got := driveAvgConsumption(value(2), nil); got != nil {
		t.Fatalf("driveAvgConsumption() = %v, want nil", *got)
	}
	if got := driveAvgConsumption(value(2), value(0)); got != nil {
		t.Fatalf("driveAvgConsumption() = %v, want nil", *got)
	}
	if got := driveAvgConsumption(value(2), value(10)); got == nil || *got != 20 {
		t.Fatalf("driveAvgConsumption() = %v, want 20", got)
	}
}
