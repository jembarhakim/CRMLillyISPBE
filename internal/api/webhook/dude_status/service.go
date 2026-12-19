package dude_status

import (
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"skripsi-be/internal/config/database"
	"skripsi-be/internal/models/entities"
	"skripsi-be/internal/notifications"
	"skripsi-be/internal/telegram"

	"gorm.io/gorm"
)

var ErrInvalidStatus = errors.New("device_name, ip_address, and status are required")
var ErrInvalidDeviceDetails = errors.New("latitude and longitude must both be valid coordinates")
var ErrInvalidDeviceName = errors.New("display_name must be at most 255 characters")
var ErrMapNameRequired = errors.New("map name is required")
var ErrMapNotFound = errors.New("network map not found")

type StatusBroadcaster interface {
	Broadcast(DeviceStatus) error
}

type Service struct {
	repository  StatusRepository
	broadcaster StatusBroadcaster
	pingMu      sync.Mutex
	pingState   PingJobStatus
	pingHost    func(string) (bool, error)
	syncStartMu   sync.Mutex
	syncMu        sync.Mutex
	syncState     RouterOSSyncStatus
	alertDown     func(device DeviceStatus, previousStatus string) bool
	alertMu       sync.Mutex
	lastAlertAt   map[string]time.Time
	alertCooldown time.Duration
	alertSem      chan struct{}
	alertRunner   func(device DeviceStatus, previousStatus string)
}

func NewService(repository StatusRepository, broadcaster StatusBroadcaster) *Service {
	cooldown := 300 * time.Second
	if raw := strings.TrimSpace(os.Getenv("NOC_ALERT_COOLDOWN_SECONDS")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed >= 0 {
			cooldown = time.Duration(parsed) * time.Second
		}
	}
	svc := &Service{
		repository:    repository,
		broadcaster:   broadcaster,
		pingHost:      pingIP,
		lastAlertAt:   make(map[string]time.Time),
		alertCooldown: cooldown,
		alertSem:      make(chan struct{}, 8),
		alertRunner:   func(device DeviceStatus, previousStatus string) { sendNOCDownAlert(device, previousStatus) },
	}
	svc.alertDown = svc.dispatchNOCDownAlert
	return svc
}

func (s *Service) dispatchNOCDownAlert(device DeviceStatus, previousStatus string) bool {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("NOC_ALERT_ENABLED")), "false") {
		return false
	}

	s.alertMu.Lock()
	if s.lastAlertAt == nil {
		s.lastAlertAt = make(map[string]time.Time)
	}
	if s.alertSem == nil {
		s.alertSem = make(chan struct{}, 8)
	}
	runner := s.alertRunner
	if runner == nil {
		runner = func(d DeviceStatus, prev string) { sendNOCDownAlert(d, prev) }
	}
	now := time.Now()
	if s.alertCooldown > 0 {
		if last, ok := s.lastAlertAt[device.IPAddress]; ok && now.Sub(last) < s.alertCooldown {
			s.alertMu.Unlock()
			return false
		}
	}
	select {
	case s.alertSem <- struct{}{}:
	default:
		s.alertMu.Unlock()
		log.Printf("[noc-alert] alert queue full, dropping alert for %s (%s)", device.DeviceName, device.IPAddress)
		return false
	}
	s.lastAlertAt[device.IPAddress] = now
	sem := s.alertSem
	s.alertMu.Unlock()

	go func() {
		defer func() { <-sem }()
		runner(device, previousStatus)
	}()
	return true
}

func sendNOCDownAlert(device DeviceStatus, previousStatus string) bool {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("NOC_ALERT_ENABLED")), "false") {
		return false
	}
	alertText := fmt.Sprintf("🚨 [NOC ALERT - PERANGKAT DOWN]\nPerangkat: %s\nIP: %s\nStatus: %s -> %s\nWaktu: %s",
		device.DeviceName, device.IPAddress, previousStatus, device.Status, time.Now().Format("2006-01-02 15:04:05"))

	sent := false
	if err := telegram.NewService().SendCustomNotification("NOC", alertText); err != nil {
		log.Printf("[noc-alert] telegram alert failed for %s (%s): %v", device.DeviceName, device.IPAddress, err)
	} else {
		sent = true
	}

	if nocPhone := strings.TrimSpace(os.Getenv("NOC_ALERT_WA_PHONE")); nocPhone != "" {
		if db := database.GetDB(); db != nil {
			dedup := fmt.Sprintf("noc-down:%s:%d", device.IPAddress, time.Now().Unix()/300)
			if err := notifications.NewService(db).EnqueueRaw(nocPhone, alertText, "noc_device_down", dedup); err != nil {
				log.Printf("[noc-alert] whatsapp alert failed for %s: %v", device.IPAddress, err)
			} else {
				sent = true
			}
		}
	}
	return sent
}

func (s *Service) ReceiveStatus(status DeviceStatus) error {
	return s.ReceiveStatusWithSource(status, "webhook")
}

func (s *Service) ReceiveStatusWithSource(status DeviceStatus, source string) error {
	status.DeviceName = strings.TrimSpace(status.DeviceName)
	status.IPAddress = strings.TrimSpace(status.IPAddress)
	status.Status = strings.TrimSpace(status.Status)
	status.MapName = normalizeMapName(status.MapName)
	if status.DeviceName == "" || status.IPAddress == "" || status.Status == "" {
		return ErrInvalidStatus
	}
	status.Status = normalizeStatus(status.Status)
	if strings.TrimSpace(source) == "" {
		source = "webhook"
	}

	var prevStatus string
	var prevDeviceID *string
	var logRepo StatusLogRepository
	if repo, ok := s.repository.(StatusLogRepository); ok {
		logRepo = repo
		if prev, err := logRepo.GetByIP(status.IPAddress); err == nil && prev != nil {
			prevStatus = normalizeStatus(prev.Status)
			prevID := prev.ID
			prevDeviceID = &prevID
		}
	}

	if err := s.repository.Upsert(status); err != nil {
		return err
	}

	if logRepo != nil && (prevDeviceID == nil || !strings.EqualFold(prevStatus, status.Status)) {
		alertSent := false
		if prevDeviceID != nil && prevStatus != "" && !isDownStatus(prevStatus) && isDownStatus(status.Status) && s.alertDown != nil {
			alertSent = s.alertDown(status, prevStatus)
		}
		if err := logRepo.AppendStatusLog(entities.DeviceStatusLog{
			DeviceID:       prevDeviceID,
			DeviceName:     status.DeviceName,
			IPAddress:      status.IPAddress,
			PreviousStatus: prevStatus,
			NewStatus:      status.Status,
			Source:         source,
			AlertSent:      alertSent,
			RecordedAt:     time.Now(),
		}); err != nil {
			log.Printf("[dude-status] failed to append device status log for %s: %v", status.IPAddress, err)
		}
	}

	return s.broadcaster.Broadcast(status)
}

func (s *Service) ListStatusLogs(ipAddress string, limit int) ([]entities.DeviceStatusLog, error) {
	if repo, ok := s.repository.(StatusLogRepository); ok {
		return repo.ListStatusLogs(ipAddress, limit)
	}
	return []entities.DeviceStatusLog{}, nil
}

func (s *Service) ListDevices() ([]entities.DudeDeviceStatus, error) {
	return s.repository.List()
}

func (s *Service) ListDownDevices(mapName string) ([]entities.DudeDeviceStatus, error) {
	if repo, ok := s.repository.(DownDeviceRepository); ok {
		return repo.ListDownByMap(mapName)
	}
	all, err := s.repository.List()
	if err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(mapName)
	out := make([]entities.DudeDeviceStatus, 0)
	for _, dev := range all {
		if !isDownStatus(dev.Status) {
			continue
		}
		if trimmed != "" && !strings.EqualFold(trimmed, "all") {
			if trimmed == "__unmapped__" && strings.TrimSpace(dev.MapName) != "" {
				continue
			} else if trimmed != "__unmapped__" && dev.MapName != trimmed {
				continue
			}
		}
		out = append(out, dev)
	}
	return out, nil
}

func (s *Service) DeleteMap(mapName string) (int64, error) {
	mapName = strings.TrimSpace(mapName)
	if mapName == "" {
		return 0, ErrMapNameRequired
	}

	deleted, err := s.repository.DeleteMap(mapName)
	if err != nil {
		return 0, err
	}
	if deleted == 0 {
		return 0, ErrMapNotFound
	}
	return deleted, nil
}

func (s *Service) PreviewCSV(reader io.Reader) (CSVPreview, error) {
	rows, err := parseDudeCSV(reader)
	if err != nil {
		return CSVPreview{}, err
	}

	preview := CSVPreview{Rows: len(rows), Maps: make([]CSVMapPreview, 0)}
	maps := make(map[string]*CSVMapPreview)
	for _, row := range rows {
		if len(row.mapNames) == 0 {
			preview.Skipped++
			continue
		}
		for _, mapName := range row.mapNames {
			entry := maps[mapName]
			if entry == nil {
				entry = &CSVMapPreview{Name: mapName}
				maps[mapName] = entry
			}
			entry.Rows++
			entry.Devices += len(row.devices)
			entry.Skipped += row.skipped
		}
		preview.Skipped += row.skipped
	}
	for _, entry := range maps {
		preview.Maps = append(preview.Maps, *entry)
	}
	sort.Slice(preview.Maps, func(i, j int) bool {
		return preview.Maps[i].Name < preview.Maps[j].Name
	})
	return preview, nil
}

func (s *Service) ImportCSV(reader io.Reader, mapName string) (CSVImportResult, error) {
	mapName = strings.TrimSpace(mapName)
	if mapName == "" {
		return CSVImportResult{}, ErrCSVMapRequired
	}

	rows, err := parseDudeCSV(reader)
	if err != nil {
		return CSVImportResult{}, err
	}

	devicesByIP := make(map[string]entities.DudeDeviceStatus)
	skipped := 0
	for _, row := range rows {
		if !row.hasMap(mapName) {
			continue
		}
		skipped += row.skipped
		for _, device := range row.devices {
			device.MapName = mapName
			devicesByIP[device.IPAddress] = device
		}
	}
	if len(devicesByIP) == 0 {
		return CSVImportResult{}, ErrCSVMapHasNoDevices
	}

	devices := make([]entities.DudeDeviceStatus, 0, len(devicesByIP))
	for _, device := range devicesByIP {
		devices = append(devices, device)
	}
	sort.Slice(devices, func(i, j int) bool {
		return devices[i].IPAddress < devices[j].IPAddress
	})

	result, err := s.repository.ImportDevices(devices)
	if err != nil {
		return CSVImportResult{}, err
	}
	return CSVImportResult{
		ImportResult: result,
		MapName:      mapName,
		Skipped:      skipped,
	}, nil
}

func (s *Service) UpdateDeviceDetails(id string, details UpdateDeviceDetailsRequest) (entities.DudeDeviceStatus, error) {
	if details.DisplayName != nil {
		displayName := strings.TrimSpace(*details.DisplayName)
		if len([]rune(displayName)) > 255 {
			return entities.DudeDeviceStatus{}, ErrInvalidDeviceName
		}
		details.DisplayName = &displayName
	}
	details.UserName = strings.TrimSpace(details.UserName)
	details.UserPhone = strings.TrimSpace(details.UserPhone)
	details.Address = strings.TrimSpace(details.Address)
	details.Notes = strings.TrimSpace(details.Notes)

	if (details.Latitude == nil) != (details.Longitude == nil) {
		return entities.DudeDeviceStatus{}, ErrInvalidDeviceDetails
	}
	if details.Latitude != nil && (*details.Latitude < -90 || *details.Latitude > 90 ||
		*details.Longitude < -180 || *details.Longitude > 180 ||
		math.IsNaN(*details.Latitude) || math.IsInf(*details.Latitude, 0) ||
		math.IsNaN(*details.Longitude) || math.IsInf(*details.Longitude, 0)) {
		return entities.DudeDeviceStatus{}, ErrInvalidDeviceDetails
	}

	device, err := s.repository.UpdateDetails(id, details)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return device, gorm.ErrRecordNotFound
	}
	return device, err
}

func statusForPing(previousStatus string, alive bool) string {
	if !alive {
		return "down"
	}

	if strings.TrimSpace(previousStatus) == "" {
		return "up"
	}
	previousStatus = normalizeStatus(previousStatus)
	if previousStatus == "partially down" || previousStatus == "unknown" {
		return previousStatus
	}
	return "up"
}

// normalizeMapName cleans map_name values sent by The Dude's [Device.NetMaps] variable.
// Unexpanded placeholders like "[Device.NetMaps]" or "%map" resolve to "".
// When a device belongs to multiple maps (comma/semicolon separated), the first non-empty map is kept.
func normalizeMapName(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if (strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]")) || strings.HasPrefix(trimmed, "%") {
		return ""
	}
	for _, part := range strings.FieldsFunc(trimmed, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r'
	}) {
		candidate := strings.TrimSpace(part)
		if candidate == "" {
			continue
		}
		if (strings.HasPrefix(candidate, "[") && strings.HasSuffix(candidate, "]")) || strings.HasPrefix(candidate, "%") {
			continue
		}
		return candidate
	}
	return ""
}
