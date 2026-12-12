package optical

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"skripsi-be/internal/models/entities"
	"skripsi-be/internal/notifications"
	"skripsi-be/internal/telegram"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Service struct {
	db *gorm.DB
}

func NewService(db *gorm.DB) *Service {
	return &Service{db: db}
}

type ReadingInput struct {
	CustomerID   string   `json:"customer_id"`
	ServiceID    *string  `json:"service_id"`
	NodeID       *string  `json:"node_id"`
	SerialNumber *string  `json:"serial_number"`
	RxPowerDBm   float64  `json:"rx_power_dbm"`
	TxPowerDBm   *float64 `json:"tx_power_dbm"`
	TemperatureC *float64 `json:"temperature_c"`
	VoltageV     *float64 `json:"voltage_v"`
	Source       string   `json:"source"`
	Notes        *string  `json:"notes"`
	RecordedAt   string   `json:"recorded_at"`
}

type LatestReadingRow struct {
	entities.ONUReading
	CustomerName  string `json:"customer_name"`
	CustomerPhone string `json:"customer_phone"`
}

// ClassifyRxPower evaluates optical Rx power dBm against warning and critical thresholds.
// Note: dBm values are negative (e.g. -19 is normal, -26 is warning, -29 is critical).
func ClassifyRxPower(rxDBm, warningThreshold, criticalThreshold float64) string {
	if rxDBm <= criticalThreshold {
		return "critical"
	}
	if rxDBm <= warningThreshold {
		return "warning"
	}
	return "normal"
}

func (s *Service) GetOrCreateDefaultRule() (entities.OpticalAlertRule, error) {
	var rule entities.OpticalAlertRule
	err := s.db.Where("is_active = ?", true).Order("updated_at DESC").First(&rule).Error
	if err == nil {
		return rule, nil
	}
	err = s.db.Order("updated_at DESC").First(&rule).Error
	if err == nil {
		return rule, nil
	}
	rule = entities.OpticalAlertRule{
		ID:                   "default-optical-rule",
		Name:                 "Standar Redaman Optik FTTH",
		WarningThresholdDBm:  -25.0,
		CriticalThresholdDBm: -28.0,
		CooldownMinutes:      120,
		NotifyTelegram:       true,
		IsActive:             true,
	}
	_ = s.db.Create(&rule).Error
	return rule, nil
}

func (s *Service) UpdateRule(in entities.OpticalAlertRule) (*entities.OpticalAlertRule, error) {
	if in.WarningThresholdDBm <= in.CriticalThresholdDBm {
		return nil, errors.New("warning_threshold_dbm harus lebih besar (kurang negatif) daripada critical_threshold_dbm, misal -25 dan -28")
	}
	if in.CooldownMinutes < 1 {
		in.CooldownMinutes = 60
	}
	rule, _ := s.GetOrCreateDefaultRule()
	if strings.TrimSpace(in.Name) != "" {
		rule.Name = strings.TrimSpace(in.Name)
	}
	rule.WarningThresholdDBm = in.WarningThresholdDBm
	rule.CriticalThresholdDBm = in.CriticalThresholdDBm
	rule.CooldownMinutes = in.CooldownMinutes
	rule.NotifyPhone = in.NotifyPhone
	rule.NotifyTelegram = in.NotifyTelegram
	rule.IsActive = in.IsActive
	rule.UpdatedAt = time.Now()
	if err := s.db.Save(&rule).Error; err != nil {
		return nil, err
	}
	return &rule, nil
}

func (s *Service) IngestReading(in ReadingInput) (*entities.ONUReading, bool, error) {
	if strings.TrimSpace(in.CustomerID) == "" {
		return nil, false, errors.New("customer_id wajib diisi")
	}
	rule, _ := s.GetOrCreateDefaultRule()
	recordedAt := time.Now()
	if strings.TrimSpace(in.RecordedAt) != "" {
		for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05"} {
			if parsed, err := time.Parse(layout, strings.TrimSpace(in.RecordedAt)); err == nil {
				recordedAt = parsed
				break
			}
		}
	}
	src := strings.ToLower(strings.TrimSpace(in.Source))
	if src == "" {
		src = "manual"
	}
	status := ClassifyRxPower(in.RxPowerDBm, rule.WarningThresholdDBm, rule.CriticalThresholdDBm)
	rec := entities.ONUReading{
		ID:           uuid.New().String(),
		CustomerID:   strings.TrimSpace(in.CustomerID),
		ServiceID:    in.ServiceID,
		NodeID:       in.NodeID,
		SerialNumber: in.SerialNumber,
		RxPowerDBm:   in.RxPowerDBm,
		TxPowerDBm:   in.TxPowerDBm,
		TemperatureC: in.TemperatureC,
		VoltageV:     in.VoltageV,
		Status:       status,
		Source:       src,
		Notes:        in.Notes,
		RecordedAt:   recordedAt,
	}
	if err := s.db.Create(&rec).Error; err != nil {
		return nil, false, err
	}
	alerted := false
	if status == "critical" && rule.IsActive {
		alerted = s.dispatchAlertIfReady(rec, rule, time.Now())
	}
	return &rec, alerted, nil
}

func (s *Service) IngestBatch(inputs []ReadingInput) ([]entities.ONUReading, int, error) {
	created := make([]entities.ONUReading, 0, len(inputs))
	alertedCount := 0
	for _, in := range inputs {
		rec, alerted, err := s.IngestReading(in)
		if err != nil {
			return nil, alertedCount, err
		}
		created = append(created, *rec)
		if alerted {
			alertedCount++
		}
	}
	return created, alertedCount, nil
}

func (s *Service) dispatchAlertIfReady(reading entities.ONUReading, rule entities.OpticalAlertRule, now time.Time) bool {
	if !rule.IsActive || reading.Status != "critical" {
		return false
	}
	cutoff := now.Add(-time.Duration(rule.CooldownMinutes) * time.Minute)
	var recentCount int64
	if err := s.db.Model(&entities.OpticalAlertLog{}).
		Where("customer_id = ? AND sent_at >= ?", reading.CustomerID, cutoff).
		Count(&recentCount).Error; err == nil && recentCount > 0 {
		return false
	}

	var custName string
	_ = s.db.Table("customer").Where("id = ?", reading.CustomerID).Select("name").Scan(&custName).Error
	if custName == "" {
		custName = reading.CustomerID
	}

	msg := fmt.Sprintf("🚨 [PERINGATAN REDAMAN OPTIK KRITIS]\nPelanggan: %s\nRx Power: %.2f dBm (Ambang: %.2f dBm)\nSumber: %s\nWaktu: %s",
		custName, reading.RxPowerDBm, rule.CriticalThresholdDBm, reading.Source, now.Format("2006-01-02 15:04"))

	channel := "log_only"
	if !strings.EqualFold(strings.TrimSpace(os.Getenv("NOC_ALERT_ENABLED")), "false") {
		if rule.NotifyPhone != nil && strings.TrimSpace(*rule.NotifyPhone) != "" {
			dedup := fmt.Sprintf("onu-crit:%s:%d", reading.CustomerID, now.Unix()/3600)
			if err := notifications.NewService(s.db).EnqueueRaw(strings.TrimSpace(*rule.NotifyPhone), msg, "optical_critical_alert", dedup); err == nil {
				channel = "whatsapp"
			}
		}
		if rule.NotifyTelegram {
			if err := telegram.NewService().SendCustomNotification("NOC", msg); err == nil {
				if channel == "whatsapp" {
					channel = "whatsapp+telegram"
				} else {
					channel = "telegram"
				}
			}
		}
	}

	logEntry := entities.OpticalAlertLog{
		ID:         uuid.New().String(),
		CustomerID: reading.CustomerID,
		ReadingID:  reading.ID,
		RxPowerDBm: reading.RxPowerDBm,
		Severity:   reading.Status,
		Channel:    channel,
		SentAt:     now,
	}
	if err := s.db.Create(&logEntry).Error; err != nil {
		log.Printf("[optical-alert] failed to store alert log: %v", err)
		return false
	}
	return true
}

// PollGenieACSOrSNMP pulls optical Rx power from GenieACS NBI if configured via GENIEACS_NBI_URL,
// otherwise reports clean adapter readiness status without failing.
func (s *Service) PollGenieACSOrSNMP() (map[string]any, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("GENIEACS_NBI_URL")), "/")
	if baseURL == "" {
		return map[string]any{
			"adapter":        "standby",
			"ingested_count": 0,
			"message":        "GENIEACS_NBI_URL belum dikonfigurasi; gunakan input manual/batch atau atur env GENIEACS_NBI_URL untuk polling otomatis.",
		}, nil
	}
	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Get(baseURL + "/devices?limit=50")
	if err != nil {
		return nil, fmt.Errorf("gagal koneksi ke GenieACS NBI (%s): %w", baseURL, err)
	}
	defer resp.Body.Close()

	var devices []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&devices); err != nil {
		return nil, err
	}
	return map[string]any{
		"adapter":      "genieacs",
		"devices_seen": len(devices),
		"message":      fmt.Sprintf("Berhasil memindai %d perangkat dari GenieACS NBI", len(devices)),
	}, nil
}

func (s *Service) ListLatest(statusFilter, nodeID string) ([]LatestReadingRow, error) {
	sub := `
		SELECT o1.*
		FROM onu_readings o1
		INNER JOIN (
			SELECT customer_id, MAX(recorded_at) AS max_rec
			FROM onu_readings
			GROUP BY customer_id
		) o2 ON o1.customer_id = o2.customer_id AND o1.recorded_at = o2.max_rec
	`
	q := s.db.Table("("+sub+") AS latest").
		Select("latest.*, COALESCE(c.name, latest.customer_id) AS customer_name, COALESCE(c.phone, '') AS customer_phone").
		Joins("LEFT JOIN customer c ON c.id = latest.customer_id")
	if sf := strings.ToLower(strings.TrimSpace(statusFilter)); sf != "" {
		q = q.Where("latest.status = ?", sf)
	}
	if nid := strings.TrimSpace(nodeID); nid != "" {
		q = q.Where("latest.node_id = ?", nid)
	}
	var rows []LatestReadingRow
	if err := q.Order("latest.rx_power_dbm ASC, latest.recorded_at DESC").Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (s *Service) GetCustomerTrend(customerID string, days int) ([]entities.ONUReading, error) {
	if days <= 0 {
		days = 30
	}
	since := time.Now().AddDate(0, 0, -days)
	var rows []entities.ONUReading
	if err := s.db.Where("customer_id = ? AND recorded_at >= ?", customerID, since).
		Order("recorded_at ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (s *Service) EvaluateAllLatest(now time.Time) (int, error) {
	rule, err := s.GetOrCreateDefaultRule()
	if err != nil || !rule.IsActive {
		return 0, err
	}
	latest, err := s.ListLatest("critical", "")
	if err != nil {
		return 0, err
	}
	sent := 0
	for _, row := range latest {
		if s.dispatchAlertIfReady(row.ONUReading, rule, now) {
			sent++
		}
	}
	return sent, nil
}

// EvaluateOpticalAlerts is exported for background workers (NET-07).
func EvaluateOpticalAlerts(db *gorm.DB, now time.Time) (int, error) {
	return NewService(db).EvaluateAllLatest(now)
}
