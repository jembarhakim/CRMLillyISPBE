package dude_status

import (
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"skripsi-be/internal/models/entities"
	"skripsi-be/internal/services"
)

const defaultRouterOSMaxPingDevices = 250

func routerOSMaxPingDevices() int {
	raw := strings.TrimSpace(os.Getenv("DUDE_ROUTEROS_PING_MAX_DEVICES"))
	if raw == "" {
		return defaultRouterOSMaxPingDevices
	}
	val, err := strconv.Atoi(raw)
	if err != nil {
		return defaultRouterOSMaxPingDevices
	}
	if val < 0 {
		return 0
	}
	return val
}

var (
	ErrRouterOSSyncRunning  = errors.New("RouterOS status sync is already running")
	ErrRouterOSNotConnected = errors.New("RouterOS API is not connected")
)

type RouterOSSyncStatus struct {
	Enabled         bool      `json:"enabled"`
	Running         bool      `json:"running"`
	IntervalSeconds int       `json:"interval_seconds"`
	Total           int       `json:"total"`
	Completed       int       `json:"completed"`
	Up              int       `json:"up"`
	Down            int       `json:"down"`
	Failed          int       `json:"failed"`
	NamesUpdated    int       `json:"names_updated"`
	LastStartedAt   time.Time `json:"last_started_at,omitempty"`
	LastFinishedAt  time.Time `json:"last_finished_at,omitempty"`
	LastError       string    `json:"last_error,omitempty"`
}

func (s *Service) RouterOSSyncStatus() RouterOSSyncStatus {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	return s.syncState
}

func (s *Service) StartRouterOSSync(client *services.RouterOSAPI) (RouterOSSyncStatus, error) {
	s.syncStartMu.Lock()
	defer s.syncStartMu.Unlock()

	if client == nil {
		return RouterOSSyncStatus{}, ErrRouterOSNotConnected
	}
	if err := client.EnsureConnected(); err != nil {
		return RouterOSSyncStatus{}, fmt.Errorf("%w: %v", ErrRouterOSNotConnected, err)
	}

	s.syncMu.Lock()
	if s.syncState.Running {
		state := s.syncState
		s.syncMu.Unlock()
		return state, ErrRouterOSSyncRunning
	}
	s.syncMu.Unlock()

	devices, err := s.repository.List()
	if err != nil {
		return RouterOSSyncStatus{}, fmt.Errorf("list devices for RouterOS sync: %w", err)
	}
	if len(devices) == 0 {
		return RouterOSSyncStatus{}, ErrNoPingTargets
	}

	records, namesErr := client.Command("/dude/device/print", "=.proplist=.id,name,address,addresses")
	namesUpdated := 0
	if namesErr == nil {
		namesUpdated, namesErr = s.syncDeviceNames(records)
	}
	if namesErr != nil {
		namesErr = fmt.Errorf("refresh The Dude device names: %w", namesErr)
		log.Printf("[dude-sync] %v", namesErr)
	}

	devices, err = s.repository.List()
	if err != nil {
		return RouterOSSyncStatus{}, fmt.Errorf("reload devices after name sync: %w", err)
	}
	if len(devices) == 0 {
		return RouterOSSyncStatus{}, ErrNoPingTargets
	}

	maxPing := routerOSMaxPingDevices()
	if maxPing <= 0 || len(devices) > maxPing {
		now := time.Now()
		s.syncMu.Lock()
		defer s.syncMu.Unlock()
		if s.syncState.Running {
			return s.syncState, ErrRouterOSSyncRunning
		}
		errMsg := ""
		if namesErr != nil {
			errMsg = namesErr.Error()
		}
		s.syncState = RouterOSSyncStatus{
			Enabled:         true,
			Running:         false,
			IntervalSeconds: s.syncState.IntervalSeconds,
			Total:           len(devices),
			Completed:       len(devices),
			NamesUpdated:    namesUpdated,
			LastStartedAt:   now,
			LastFinishedAt:  now,
			LastError:       errMsg,
		}
		log.Printf("[dude-sync] synced %d names via /dude/device/print; skipped per-IP RouterOS ping (%d devices > limit %d, relying on The Dude webhooks)", namesUpdated, len(devices), maxPing)
		return s.syncState, nil
	}

	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	if s.syncState.Running {
		return s.syncState, ErrRouterOSSyncRunning
	}
	s.syncState = RouterOSSyncStatus{
		Enabled:         true,
		Running:         true,
		IntervalSeconds: s.syncState.IntervalSeconds,
		Total:           len(devices),
		NamesUpdated:    namesUpdated,
		LastStartedAt:   time.Now(),
	}
	if namesErr != nil {
		s.syncState.LastError = namesErr.Error()
	}
	state := s.syncState
	go s.runRouterOSSync(client, devices, namesErr)
	return state, nil
}

func (s *Service) syncDeviceNames(records []map[string]string) (int, error) {
	namesByIP := make(map[string]string)
	for _, record := range records {
		name := strings.TrimSpace(record["name"])
		if name == "" {
			name = strings.TrimSpace(record["device-name"])
		}
		if name == "" {
			continue
		}
		for _, field := range []string{"address", "addresses", "ip-address", "host", "ip"} {
			for _, address := range strings.FieldsFunc(record[field], func(r rune) bool {
				return r == ',' || r == ';' || r == '\n' || r == '\r'
			}) {
				if ip := normalizeRouterOSDeviceAddress(address); ip != "" {
					namesByIP[ip] = name
				}
			}
		}
	}
	return s.repository.SyncDeviceNames(namesByIP)
}

func normalizeRouterOSDeviceAddress(address string) string {
	address = strings.Trim(strings.TrimSpace(address), "[]")
	if ip := net.ParseIP(address); ip != nil {
		return ip.String()
	}
	if _, network, err := net.ParseCIDR(address); err == nil {
		return network.IP.String()
	}
	return ""
}

func (s *Service) StartRouterOSSyncLoop(interval time.Duration, clientProvider func() *services.RouterOSAPI) {
	if interval <= 0 {
		interval = time.Minute
	}
	s.syncMu.Lock()
	s.syncState.Enabled = true
	s.syncState.IntervalSeconds = int(interval.Seconds())
	s.syncMu.Unlock()

	timer := time.NewTimer(15 * time.Second)
	defer timer.Stop()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-timer.C:
			s.startScheduledRouterOSSync(clientProvider)
		case <-ticker.C:
			s.startScheduledRouterOSSync(clientProvider)
		}
	}
}

func (s *Service) startScheduledRouterOSSync(clientProvider func() *services.RouterOSAPI) {
	client := clientProvider()
	if client == nil {
		s.recordRouterOSSyncFailure(ErrRouterOSNotConnected)
		return
	}
	if _, err := s.StartRouterOSSync(client); err != nil && !errors.Is(err, ErrRouterOSSyncRunning) {
		s.recordRouterOSSyncFailure(err)
	}
}

func (s *Service) runRouterOSSync(client *services.RouterOSAPI, devices []entities.DudeDeviceStatus, firstErr error) {
	for _, device := range devices {
		alive, err := client.Ping(device.IPAddress)
		if err != nil {
			log.Printf("[dude-sync] failed to check %q (%s): %v", device.Name, device.IPAddress, err)
			s.recordRouterOSSyncResult(false, false, err)
			if firstErr == nil {
				firstErr = err
			}
			continue
		}

		if err := s.ReceiveStatusWithSource(DeviceStatus{
			DeviceName: device.Name,
			IPAddress:  device.IPAddress,
			Status:     statusForPing(device.Status, alive),
		}, "routeros_ping"); err != nil {
			log.Printf("[dude-sync] failed to persist status for %q (%s): %v", device.Name, device.IPAddress, err)
			s.recordRouterOSSyncResult(false, false, err)
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		s.recordRouterOSSyncResult(alive, true, nil)
	}

	s.syncMu.Lock()
	s.syncState.Running = false
	s.syncState.LastFinishedAt = time.Now()
	if firstErr != nil {
		s.syncState.LastError = firstErr.Error()
	}
	s.syncMu.Unlock()
}

func (s *Service) recordRouterOSSyncFailure(err error) {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	s.syncState.LastError = err.Error()
	s.syncState.LastFinishedAt = time.Now()
}

func (s *Service) recordRouterOSSyncResult(alive, success bool, err error) {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	s.syncState.Completed++
	if !success {
		s.syncState.Failed++
		if err != nil && s.syncState.LastError == "" {
			s.syncState.LastError = err.Error()
		}
		return
	}
	if alive {
		s.syncState.Up++
	} else {
		s.syncState.Down++
	}
}
