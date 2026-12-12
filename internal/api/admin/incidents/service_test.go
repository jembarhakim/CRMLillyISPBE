package incidents

import "testing"

func TestMassIncidentThresholdAndAutoResolve(t *testing.T) {
	if ShouldTriggerMassIncident(4, 5) {
		t.Fatalf("expected 4 < 5 not to trigger")
	}
	if !ShouldTriggerMassIncident(5, 5) {
		t.Fatalf("expected 5 >= 5 to trigger")
	}
	if ShouldAutoResolveIncident(10, 7) {
		t.Fatalf("expected 7/10 (70%%) not to auto-resolve")
	}
	if !ShouldAutoResolveIncident(10, 8) {
		t.Fatalf("expected 8/10 (80%%) to auto-resolve")
	}
}
