package bandwidth

import (
	"testing"
	"time"

	"skripsi-be/internal/models/entities"
)

func TestComputeMRTGStats(t *testing.T) {
	now := time.Now()
	samples := []entities.BandwidthSample{
		{RxBps: 10_000_000, TxBps: 5_000_000, RecordedAt: now.Add(-10 * time.Minute)},
		{RxBps: 30_000_000, TxBps: 15_000_000, RecordedAt: now},
	}
	pts, stats := ComputeMRTGStats(samples, "24h")
	if len(pts) != 2 {
		t.Fatalf("expected 2 points, got %d", len(pts))
	}
	if stats.AvgRxMbps != 20.0 || stats.PeakRxMbps != 30.0 || stats.CurrentRxMbps != 30.0 {
		t.Fatalf("unexpected Rx stats: %+v", stats)
	}
	if stats.AvgTxMbps != 10.0 || stats.PeakTxMbps != 15.0 || stats.CurrentTxMbps != 15.0 {
		t.Fatalf("unexpected Tx stats: %+v", stats)
	}
}
