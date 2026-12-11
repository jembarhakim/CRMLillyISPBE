package ticketapi

import (
	"encoding/base64"
	"testing"
)

func TestValidateWOStageTransition(t *testing.T) {
	validPairs := [][2]string{
		{"", "accepted"},
		{"open", "accepted"},
		{"open", "otw"},
		{"accepted", "otw"},
		{"otw", "in_progress"},
		{"in_progress", "completed"},
		{"completed", "verified"},
		{"completed", "rejected"},
		{"rejected", "in_progress"},
		{"in_progress", "in_progress"},
	}
	for _, pair := range validPairs {
		if err := ValidateWOStageTransition(pair[0], pair[1]); err != nil {
			t.Fatalf("expected valid transition %q -> %q, got error: %v", pair[0], pair[1], err)
		}
	}

	invalidPairs := [][2]string{
		{"open", "completed"},
		{"open", "verified"},
		{"accepted", "verified"},
		{"verified", "in_progress"},
		{"verified", "rejected"},
		{"open", ""},
	}
	for _, pair := range invalidPairs {
		if err := ValidateWOStageTransition(pair[0], pair[1]); err == nil {
			t.Fatalf("expected error for invalid transition %q -> %q", pair[0], pair[1])
		}
	}
}

func TestValidateOpticalPowerAndGPS(t *testing.T) {
	if err := ValidateOpticalPower(-18.5); err != nil {
		t.Fatalf("unexpected error for -18.5 dBm: %v", err)
	}
	if err := ValidateOpticalPower(-60.0); err == nil {
		t.Fatalf("expected error for -60.0 dBm")
	}
	if err := ValidateOpticalPower(12.0); err == nil {
		t.Fatalf("expected error for +12.0 dBm")
	}

	if err := ValidateGPSCoords(-8.1598, 113.7231); err != nil {
		t.Fatalf("unexpected error for valid Jember GPS: %v", err)
	}
	if err := ValidateGPSCoords(0, 0); err == nil {
		t.Fatalf("expected error for (0,0) GPS")
	}
	if err := ValidateGPSCoords(95, 113); err == nil {
		t.Fatalf("expected error for out-of-range latitude")
	}
}

func TestDecodeSignatureDataURL(t *testing.T) {
	// Minimal PNG header + IHDR bytes
	pngBytes := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00}
	valid := "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes)
	out, err := DecodeSignatureDataURL(valid)
	if err != nil {
		t.Fatalf("expected valid PNG signature decode, got error: %v", err)
	}
	if len(out) != len(pngBytes) {
		t.Fatalf("expected %d decoded bytes, got %d", len(pngBytes), len(out))
	}

	if _, err := DecodeSignatureDataURL("data:image/jpeg;base64,AAAA"); err == nil {
		t.Fatalf("expected error for non-PNG prefix")
	}
	invalidContent := "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("not-a-png"))
	if _, err := DecodeSignatureDataURL(invalidContent); err == nil {
		t.Fatalf("expected error for invalid PNG magic bytes")
	}
}

func TestParseFlexibleDateTime(t *testing.T) {
	validInputs := []string{
		"2026-12-12T10:00:00",
		"2026-12-12T10:00:00.000",
		"2026-12-12T10:00",
		"2026-12-12 10:00:00",
		"2026-12-12",
		"2026-12-12T10:00:00+07:00",
	}
	for _, raw := range validInputs {
		parsed, err := parseFlexibleDateTime(raw)
		if err != nil {
			t.Fatalf("expected %q to parse cleanly, got error: %v", raw, err)
		}
		if parsed == nil || parsed.IsZero() {
			t.Fatalf("expected non-nil parsed timestamp for %q", raw)
		}
	}
	if parsed, err := parseFlexibleDateTime("   "); err != nil || parsed != nil {
		t.Fatalf("expected (nil, nil) for blank input, got (%v, %v)", parsed, err)
	}
}

