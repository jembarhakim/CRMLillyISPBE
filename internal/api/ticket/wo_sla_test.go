package ticketapi

import "testing"

func TestDefaultSLATargetHours(t *testing.T) {
	cases := []struct {
		cls  string
		prio string
		want int
	}{
		{"gangguan", "critical", 4},
		{"gangguan", "high", 8},
		{"gangguan", "normal", 24},
		{"psb", "normal", 48},
		{"psb", "high", 24},
		{"dismantle", "normal", 72},
		{"lainnya", "normal", 48},
		{"", "", 24},
	}

	for _, tc := range cases {
		if got := DefaultSLATargetHours(tc.cls, tc.prio); got != tc.want {
			t.Fatalf("DefaultSLATargetHours(%q, %q) = %d, want %d", tc.cls, tc.prio, got, tc.want)
		}
	}
}

