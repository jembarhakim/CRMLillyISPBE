package dashboard

import "testing"

func TestNormalizeIPAddress(t *testing.T) {
	tests := map[string]string{
		"10.3.2.79":       "10.3.2.79",
		" 10.3.2.79/32 ":  "10.3.2.79",
		"010.003.002.079": "010.003.002.079",
	}

	for input, expected := range tests {
		if actual := normalizeIPAddress(input); actual != expected {
			t.Errorf("normalizeIPAddress(%q) = %q, want %q", input, actual, expected)
		}
	}
}

func TestNormalizeNetwatchStatus(t *testing.T) {
	tests := map[string]string{
		"up":          "up",
		" reachable ": "up",
		"DOWN":        "down",
		"timeout":     "down",
		"":            "unknown",
	}

	for input, expected := range tests {
		if actual := normalizeNetwatchStatus(input); actual != expected {
			t.Errorf("normalizeNetwatchStatus(%q) = %q, want %q", input, actual, expected)
		}
	}
}
