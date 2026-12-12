package invoice

import (
	"testing"

	"skripsi-be/internal/models/entities"
)

func TestCalculateLateFeeAmount(t *testing.T) {
	fixedCfg := entities.LateFeeConfig{FeeType: "fixed", FeeValue: 15000, MaxFee: 50000}
	if got := CalculateLateFeeAmount(fixedCfg, 200000, 4); got != 15000 {
		t.Fatalf("expected fixed fee 15000, got %d", got)
	}

	pctCfg := entities.LateFeeConfig{FeeType: "percent", FeeValue: 10, MaxFee: 25000}
	if got := CalculateLateFeeAmount(pctCfg, 200000, 2); got != 20000 {
		t.Fatalf("expected percent fee 20000, got %d", got)
	}
	if got := CalculateLateFeeAmount(pctCfg, 500000, 2); got != 25000 {
		t.Fatalf("expected capped max fee 25000, got %d", got)
	}
	if got := CalculateLateFeeAmount(pctCfg, 200000, 0); got != 0 {
		t.Fatalf("expected 0 when not late, got %d", got)
	}
}
