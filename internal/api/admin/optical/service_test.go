package optical

import "testing"

func TestClassifyRxPower(t *testing.T) {
	cases := []struct {
		rx   float64
		want string
	}{
		{-18.5, "normal"},
		{-24.9, "normal"},
		{-25.0, "warning"},
		{-27.4, "warning"},
		{-28.0, "critical"},
		{-31.2, "critical"},
	}
	for _, tc := range cases {
		if got := ClassifyRxPower(tc.rx, -25.0, -28.0); got != tc.want {
			t.Fatalf("rx=%.2f: expected %s, got %s", tc.rx, tc.want, got)
		}
	}
}
