package bandwidth

import (
	"errors"
	"math"
	"strings"
	"time"

	"skripsi-be/internal/models/entities"
	"skripsi-be/internal/services"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Service struct {
	db *gorm.DB
}

func NewService(db *gorm.DB) *Service {
	return &Service{db: db}
}

type SampleInput struct {
	CustomerID    string  `json:"customer_id"`
	ServiceID     *string `json:"service_id"`
	InterfaceName *string `json:"interface_name"`
	RxBps         int64   `json:"rx_bps"`
	TxBps         int64   `json:"tx_bps"`
	Source        string  `json:"source"`
	RecordedAt    string  `json:"recorded_at"`
}

type MRTGPoint struct {
	Timestamp  time.Time `json:"timestamp"`
	RxBps      int64     `json:"rx_bps"`
	TxBps      int64     `json:"tx_bps"`
	RxMbps     float64   `json:"rx_mbps"`
	TxMbps     float64   `json:"tx_mbps"`
	Label      string    `json:"label"`
}

type MRTGStats struct {
	AvgRxMbps     float64 `json:"avg_rx_mbps"`
	AvgTxMbps     float64 `json:"avg_tx_mbps"`
	PeakRxMbps    float64 `json:"peak_rx_mbps"`
	PeakTxMbps    float64 `json:"peak_tx_mbps"`
	CurrentRxMbps float64 `json:"current_rx_mbps"`
	CurrentTxMbps float64 `json:"current_tx_mbps"`
	SampleCount   int     `json:"sample_count"`
}

type MRTGResponse struct {
	CustomerID string      `json:"customer_id"`
	Range      string      `json:"range"`
	Stats      MRTGStats   `json:"stats"`
	Points     []MRTGPoint `json:"points"`
}

func BpsToMbps(bps int64) float64 {
	return math.Round((float64(bps)/1_000_000.0)*1000) / 1000
}

func ComputeMRTGStats(samples []entities.BandwidthSample, rangeStr string) ([]MRTGPoint, MRTGStats) {
	points := make([]MRTGPoint, 0, len(samples))
	var stats MRTGStats
	stats.SampleCount = len(samples)
	if len(samples) == 0 {
		return points, stats
	}

	var sumRx, sumTx float64
	timeFmt := "15:04"
	if rangeStr == "7d" || rangeStr == "30d" {
		timeFmt = "02/01 15:04"
	}

	for _, s := range samples {
		rxM := BpsToMbps(s.RxBps)
		txM := BpsToMbps(s.TxBps)
		sumRx += rxM
		sumTx += txM
		if rxM > stats.PeakRxMbps {
			stats.PeakRxMbps = rxM
		}
		if txM > stats.PeakTxMbps {
			stats.PeakTxMbps = txM
		}
		points = append(points, MRTGPoint{
			Timestamp: s.RecordedAt,
			RxBps:     s.RxBps,
			TxBps:     s.TxBps,
			RxMbps:    rxM,
			TxMbps:    txM,
			Label:     s.RecordedAt.Format(timeFmt),
		})
	}
	n := float64(len(samples))
	stats.AvgRxMbps = math.Round((sumRx/n)*1000) / 1000
	stats.AvgTxMbps = math.Round((sumTx/n)*1000) / 1000
	last := points[len(points)-1]
	stats.CurrentRxMbps = last.RxMbps
	stats.CurrentTxMbps = last.TxMbps
	return points, stats
}

func (s *Service) IngestSamples(inputs []SampleInput) ([]entities.BandwidthSample, error) {
	created := make([]entities.BandwidthSample, 0, len(inputs))
	for _, in := range inputs {
		if strings.TrimSpace(in.CustomerID) == "" {
			return nil, errors.New("customer_id wajib diisi")
		}
		if in.RxBps < 0 || in.TxBps < 0 {
			return nil, errors.New("rx_bps dan tx_bps tidak boleh negatif")
		}
		recAt := time.Now()
		if strings.TrimSpace(in.RecordedAt) != "" {
			for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05"} {
				if parsed, err := time.Parse(layout, strings.TrimSpace(in.RecordedAt)); err == nil {
					recAt = parsed
					break
				}
			}
		}
		src := strings.ToLower(strings.TrimSpace(in.Source))
		if src == "" {
			src = "manual"
		}
		row := entities.BandwidthSample{
			ID:            uuid.New().String(),
			CustomerID:    strings.TrimSpace(in.CustomerID),
			ServiceID:     in.ServiceID,
			InterfaceName: in.InterfaceName,
			RxBps:         in.RxBps,
			TxBps:         in.TxBps,
			Source:        src,
			RecordedAt:    recAt,
		}
		if err := s.db.Create(&row).Error; err != nil {
			return nil, err
		}
		created = append(created, row)
	}
	return created, nil
}

func (s *Service) GetCustomerMRTG(customerID, rangeParam string) (*MRTGResponse, error) {
	rng := strings.ToLower(strings.TrimSpace(rangeParam))
	dur := 24 * time.Hour
	switch rng {
	case "7d":
		dur = 7 * 24 * time.Hour
	case "30d":
		dur = 30 * 24 * time.Hour
	default:
		rng = "24h"
	}
	since := time.Now().Add(-dur)
	var samples []entities.BandwidthSample
	if err := s.db.Where("customer_id = ? AND recorded_at >= ?", customerID, since).
		Order("recorded_at ASC").
		Limit(2000).
		Find(&samples).Error; err != nil {
		return nil, err
	}
	points, stats := ComputeMRTGStats(samples, rng)
	return &MRTGResponse{
		CustomerID: customerID,
		Range:      rng,
		Stats:      stats,
		Points:     points,
	}, nil
}

// PruneOldSamples deletes MRTG samples older than retentionDays (default 30 days) (NET-10).
func PruneOldSamples(db *gorm.DB, retentionDays int) (int64, error) {
	if retentionDays <= 0 {
		retentionDays = 30
	}
	cutoff := time.Now().AddDate(0, 0, -retentionDays)
	res := db.Where("recorded_at < ?", cutoff).Delete(&entities.BandwidthSample{})
	return res.RowsAffected, res.Error
}

func (s *Service) PollMikroTikStatus() map[string]any {
	client := services.GetSharedRouterOSAPI()
	if client == nil {
		return map[string]any{
			"connected": false,
			"sampled":   0,
			"message":   "RouterOS API belum terhubung; gunakan ingest sampel (/api/admin/bandwidth/samples) atau hubungkan MikroTik.",
		}
	}
	return map[string]any{
		"connected": true,
		"sampled":   0,
		"message":   "RouterOS API terhubung dan siap menerima polling queue/interface.",
	}
}
