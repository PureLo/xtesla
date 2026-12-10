package store

import "testing"

func TestClassifyCharge(t *testing.T) {
	power := func(value int) *int { return &value }

	tests := []struct {
		name        string
		fast        bool
		maxPower    *int
		sampleCount int
		want        string
	}{
		{name: "no samples", sampleCount: 0, want: ""},
		{name: "fast flag", fast: true, maxPower: power(7), sampleCount: 10, want: "fast"},
		{name: "high power fallback", maxPower: power(60), sampleCount: 10, want: "fast"},
		{name: "slow charge", maxPower: power(7), sampleCount: 10, want: "slow"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := classifyCharge(test.fast, test.maxPower, test.sampleCount); got != test.want {
				t.Fatalf("classifyCharge() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestChargeRangeGain(t *testing.T) {
	value := func(input float64) *float64 { return &input }

	if got := chargeRangeGain(nil, value(100)); got != nil {
		t.Fatalf("chargeRangeGain() = %v, want nil", *got)
	}
	if got := chargeRangeGain(value(100), value(180)); got == nil || *got != 80 {
		t.Fatalf("chargeRangeGain() = %v, want 80", got)
	}
	if got := chargeRangeGain(value(180), value(100)); got == nil || *got != 0 {
		t.Fatalf("chargeRangeGain() = %v, want 0", got)
	}
}
