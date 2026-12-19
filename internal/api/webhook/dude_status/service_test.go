package dude_status

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"skripsi-be/internal/models/entities"
)

type fakeStatusRepository struct {
	status      DeviceStatus
	devices     []entities.DudeDeviceStatus
	err         error
	calls       int
	updateCalls int
	updateInput UpdateDeviceDetailsRequest
	imported    []entities.DudeDeviceStatus
	syncedNames map[string]string
	syncCount   int
	deleteCalls int
	deleteName  string
	deleteCount int64
}

func (r *fakeStatusRepository) Upsert(status DeviceStatus) error {
	r.status = status
	r.calls++
	return r.err
}

func (r *fakeStatusRepository) List() ([]entities.DudeDeviceStatus, error) {
	return r.devices, r.err
}

func (r *fakeStatusRepository) ListImported() ([]entities.DudeDeviceStatus, error) {
	return r.devices, r.err
}

func (r *fakeStatusRepository) ImportDevices(devices []entities.DudeDeviceStatus) (ImportResult, error) {
	r.imported = append(r.imported, devices...)
	return ImportResult{Created: len(devices), Total: len(devices)}, r.err
}

func (r *fakeStatusRepository) SyncDeviceNames(namesByIP map[string]string) (int, error) {
	r.syncedNames = namesByIP
	return r.syncCount, r.err
}

func (r *fakeStatusRepository) UpdateDetails(_ string, details UpdateDeviceDetailsRequest) (entities.DudeDeviceStatus, error) {
	r.updateCalls++
	r.updateInput = details
	return entities.DudeDeviceStatus{}, r.err
}

func (r *fakeStatusRepository) DeleteMap(mapName string) (int64, error) {
	r.deleteCalls++
	r.deleteName = mapName
	return r.deleteCount, r.err
}

type fakeStatusBroadcaster struct {
	status DeviceStatus
	err    error
	calls  int
}

func (b *fakeStatusBroadcaster) Broadcast(status DeviceStatus) error {
	b.status = status
	b.calls++
	return b.err
}

func TestLastDownAtForImport(t *testing.T) {
	now := time.Date(2026, time.November, 12, 8, 0, 0, 0, time.UTC)
	previousDownAt := now.Add(-time.Hour)
	tests := []struct {
		name           string
		status         string
		previousStatus string
		previousDownAt *time.Time
		want           *time.Time
	}{
		{name: "new device imported down", status: "down", want: &now},
		{name: "device changes from up to down", status: "down", previousStatus: "up", previousDownAt: &previousDownAt, want: &now},
		{name: "reimport while still down preserves time", status: "down", previousStatus: "down", previousDownAt: &previousDownAt, want: &previousDownAt},
		{name: "up status clears last down time", status: "up", previousStatus: "down", previousDownAt: &previousDownAt},
		{name: "online status clears last down time", status: "online", previousStatus: "down", previousDownAt: &previousDownAt},
		{name: "new device imported up", status: "up"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := lastDownAtForImport(test.status, test.previousStatus, test.previousDownAt, now)
			if (got == nil) != (test.want == nil) {
				t.Fatalf("lastDownAtForImport() = %v, want %v", got, test.want)
			}
			if got != nil && !got.Equal(*test.want) {
				t.Fatalf("lastDownAtForImport() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestReceiveStatusPersistsAndBroadcastsTrimmedPayload(t *testing.T) {
	repository := &fakeStatusRepository{}
	broadcaster := &fakeStatusBroadcaster{}
	service := NewService(repository, broadcaster)
	input := DeviceStatus{
		DeviceName: " Router Office ",
		IPAddress:  " 192.168.1.1 ",
		Status:     " up ",
	}
	if err := service.ReceiveStatus(input); err != nil {
		t.Fatalf("ReceiveStatus() error = %v", err)
	}

	want := DeviceStatus{
		DeviceName: "Router Office",
		IPAddress:  "192.168.1.1",
		Status:     "up",
	}
	if repository.calls != 1 || repository.status != want {
		t.Fatalf("repository got (%d calls, %#v), want (1 call, %#v)", repository.calls, repository.status, want)
	}
	if broadcaster.calls != 1 || broadcaster.status != want {
		t.Fatalf("broadcaster got (%d calls, %#v), want (1 call, %#v)", broadcaster.calls, broadcaster.status, want)
	}
}

func TestReceiveStatusNormalizesAllSupportedStatuses(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{input: " UP ", want: "up"},
		{input: "DOWN", want: "down"},
		{input: "Partially Down", want: "partially down"},
		{input: "UNKNOWN", want: "unknown"},
	}

	for _, test := range tests {
		t.Run(test.want, func(t *testing.T) {
			repository := &fakeStatusRepository{}
			broadcaster := &fakeStatusBroadcaster{}
			service := NewService(repository, broadcaster)

			if err := service.ReceiveStatus(DeviceStatus{
				DeviceName: "Router",
				IPAddress:  "192.168.1.1",
				Status:     test.input,
			}); err != nil {
				t.Fatalf("ReceiveStatus() error = %v", err)
			}
			if repository.status.Status != test.want || broadcaster.status.Status != test.want {
				t.Fatalf("persisted/broadcast statuses = %q/%q, want %q",
					repository.status.Status, broadcaster.status.Status, test.want)
			}
		})
	}
}

func TestIsDownStatus(t *testing.T) {
	for _, status := range []string{"down", "DOWN", " offline "} {
		if !isDownStatus(status) {
			t.Errorf("isDownStatus(%q) = false, want true", status)
		}
	}
	for _, status := range []string{"up", "partially down", "unknown"} {
		if isDownStatus(status) {
			t.Errorf("isDownStatus(%q) = true, want false", status)
		}
	}
}

func TestStatusForPingPreservesDetailedStatusesWhileReachable(t *testing.T) {
	tests := []struct {
		name           string
		previousStatus string
		alive          bool
		want           string
	}{
		{name: "up remains up", previousStatus: "up", alive: true, want: "up"},
		{name: "down recovers to up", previousStatus: "down", alive: true, want: "up"},
		{name: "partial status is preserved", previousStatus: "partially down", alive: true, want: "partially down"},
		{name: "unknown status is preserved", previousStatus: "unknown", alive: true, want: "unknown"},
		{name: "unreachable device becomes down", previousStatus: "partially down", alive: false, want: "down"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := statusForPing(test.previousStatus, test.alive); got != test.want {
				t.Errorf("statusForPing(%q, %t) = %q, want %q",
					test.previousStatus, test.alive, got, test.want)
			}
		})
	}
}

func TestPreviewCSVReturnsMapCountsAndSkipsInvalidAddresses(t *testing.T) {
	service := NewService(&fakeStatusRepository{}, &fakeStatusBroadcaster{})
	csv := "Flag,Name,Addresses,Maps\nup,Router A,10.0.0.1,Map A\ndown,Router B,\"10.0.0.2,invalid\",Map A\nup,Router C,10.0.1.1,Map B\n"

	preview, err := service.PreviewCSV(strings.NewReader(csv))
	if err != nil {
		t.Fatalf("PreviewCSV() error = %v", err)
	}
	if preview.Rows != 3 || len(preview.Maps) != 2 {
		t.Fatalf("PreviewCSV() = %+v, want three rows across two maps", preview)
	}
	if preview.Maps[0].Name != "Map A" || preview.Maps[0].Devices != 2 || preview.Maps[0].Skipped != 1 {
		t.Errorf("Map A preview = %+v, want two devices and one skipped address", preview.Maps[0])
	}
}

func TestImportCSVSelectsMapAndNormalizesStatus(t *testing.T) {
	repository := &fakeStatusRepository{}
	service := NewService(repository, &fakeStatusBroadcaster{})
	csv := "Flag,Name,Addresses,Maps\nup,Router A,10.0.0.1,Map A\ndown,Router B,10.0.0.2,Map A\nup,Router C,10.0.1.1,Map B\n"

	result, err := service.ImportCSV(strings.NewReader(csv), "Map A")
	if err != nil {
		t.Fatalf("ImportCSV() error = %v", err)
	}
	if result.Created != 2 || result.Total != 2 || result.MapName != "Map A" {
		t.Fatalf("ImportCSV() = %+v, want two imported devices for Map A", result)
	}
	if len(repository.imported) != 2 {
		t.Fatalf("imported %d devices, want 2", len(repository.imported))
	}
	if repository.imported[0].MapName != "Map A" || repository.imported[0].Status != "up" ||
		repository.imported[1].Status != "down" {
		t.Errorf("imported devices = %+v, want map-scoped UP and DOWN devices", repository.imported)
	}
}

func TestImportCSVRejectsUnknownMap(t *testing.T) {
	service := NewService(&fakeStatusRepository{}, &fakeStatusBroadcaster{})
	_, err := service.ImportCSV(strings.NewReader("Name,Addresses,Maps\nRouter,10.0.0.1,Map A\n"), "Map B")
	if !errors.Is(err, ErrCSVMapHasNoDevices) {
		t.Fatalf("ImportCSV() error = %v, want %v", err, ErrCSVMapHasNoDevices)
	}
}

func TestSyncDeviceNamesNormalizesRouterOSAddresses(t *testing.T) {
	repository := &fakeStatusRepository{syncCount: 1}
	service := NewService(repository, &fakeStatusBroadcaster{})

	updated, err := service.syncDeviceNames([]map[string]string{
		{"name": " rnd-polije ", "address": " 192.0.2.10/32 "},
		{"name": "Router IPv6", "ip-address": "2001:db8::1"},
		{"name": "Router Host", "host": "192.0.2.12"},
		{"device-name": "Router Multiple", "addresses": "192.0.2.13/32, 192.0.2.14"},
		{"name": "Missing address"},
		{"address": "192.0.2.11"},
		{"name": "Invalid IP", "address": "router.local"},
	})
	if err != nil {
		t.Fatalf("syncDeviceNames() error = %v", err)
	}
	if updated != 1 {
		t.Fatalf("syncDeviceNames() updated = %d, want 1", updated)
	}
	want := map[string]string{
		"192.0.2.10":  "rnd-polije",
		"2001:db8::1": "Router IPv6",
		"192.0.2.12":  "Router Host",
		"192.0.2.13":  "Router Multiple",
		"192.0.2.14":  "Router Multiple",
	}
	if !reflect.DeepEqual(repository.syncedNames, want) {
		t.Fatalf("synced names = %#v, want %#v", repository.syncedNames, want)
	}
}

func TestReceiveStatusRejectsMissingFields(t *testing.T) {
	tests := []struct {
		name   string
		status DeviceStatus
	}{
		{name: "device name"},
		{name: "IP address", status: DeviceStatus{DeviceName: "Router", Status: "up"}},
		{name: "status", status: DeviceStatus{DeviceName: "Router", IPAddress: "192.168.1.1"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repository := &fakeStatusRepository{}
			broadcaster := &fakeStatusBroadcaster{}
			service := NewService(repository, broadcaster)

			if err := service.ReceiveStatus(test.status); !errors.Is(err, ErrInvalidStatus) {
				t.Fatalf("ReceiveStatus() error = %v, want %v", err, ErrInvalidStatus)
			}
			if repository.calls != 0 || broadcaster.calls != 0 {
				t.Fatalf("invalid status caused side effects: repository=%d broadcaster=%d", repository.calls, broadcaster.calls)
			}
		})
	}
}

func TestReceiveStatusDoesNotBroadcastAfterPersistenceFailure(t *testing.T) {
	repository := &fakeStatusRepository{err: errors.New("database unavailable")}
	broadcaster := &fakeStatusBroadcaster{}
	service := NewService(repository, broadcaster)

	err := service.ReceiveStatus(DeviceStatus{
		DeviceName: "Router",
		IPAddress:  "192.168.1.1",
		Status:     "up",
	})
	if err == nil {
		t.Fatal("ReceiveStatus() error = nil, want persistence error")
	}
	if repository.calls != 1 || broadcaster.calls != 0 {
		t.Fatalf("got repository=%d broadcaster=%d calls, want repository=1 broadcaster=0", repository.calls, broadcaster.calls)
	}
}

func TestUpdateDeviceDetailsRejectsIncompleteCoordinates(t *testing.T) {
	repository := &fakeStatusRepository{}
	service := NewService(repository, &fakeStatusBroadcaster{})
	latitude := -6.2

	_, err := service.UpdateDeviceDetails("device-id", UpdateDeviceDetailsRequest{
		Latitude: &latitude,
	})
	if !errors.Is(err, ErrInvalidDeviceDetails) {
		t.Fatalf("UpdateDeviceDetails() error = %v, want %v", err, ErrInvalidDeviceDetails)
	}
	if repository.updateCalls != 0 {
		t.Fatalf("invalid coordinates caused %d repository updates, want 0", repository.updateCalls)
	}
}

func TestUpdateDeviceDetailsTrimsWebsiteDisplayName(t *testing.T) {
	repository := &fakeStatusRepository{}
	service := NewService(repository, &fakeStatusBroadcaster{})
	displayName := "  RND Polije  "

	if _, err := service.UpdateDeviceDetails("device-id", UpdateDeviceDetailsRequest{
		DisplayName: &displayName,
	}); err != nil {
		t.Fatalf("UpdateDeviceDetails() error = %v", err)
	}
	if repository.updateInput.DisplayName == nil || *repository.updateInput.DisplayName != "RND Polije" {
		t.Fatalf("stored display name = %v, want trimmed name", repository.updateInput.DisplayName)
	}
}

func TestUpdateDeviceDetailsRejectsLongWebsiteDisplayName(t *testing.T) {
	repository := &fakeStatusRepository{}
	service := NewService(repository, &fakeStatusBroadcaster{})
	displayName := strings.Repeat("x", 256)

	if _, err := service.UpdateDeviceDetails("device-id", UpdateDeviceDetailsRequest{
		DisplayName: &displayName,
	}); !errors.Is(err, ErrInvalidDeviceName) {
		t.Fatalf("UpdateDeviceDetails() error = %v, want %v", err, ErrInvalidDeviceName)
	}
	if repository.updateCalls != 0 {
		t.Fatalf("invalid display name caused %d repository updates, want 0", repository.updateCalls)
	}
}

func TestDeleteMapTrimsNameAndReturnsDeletedCount(t *testing.T) {
	repository := &fakeStatusRepository{deleteCount: 3}
	service := NewService(repository, &fakeStatusBroadcaster{})

	deleted, err := service.DeleteMap("  Main Map  ")
	if err != nil {
		t.Fatalf("DeleteMap() error = %v", err)
	}
	if deleted != 3 || repository.deleteName != "Main Map" || repository.deleteCalls != 1 {
		t.Fatalf("DeleteMap() = (%d, %q, %d calls), want (3, Main Map, 1 call)", deleted, repository.deleteName, repository.deleteCalls)
	}
}

func TestDeleteMapRejectsEmptyNameAndMissingMap(t *testing.T) {
	repository := &fakeStatusRepository{}
	service := NewService(repository, &fakeStatusBroadcaster{})

	if _, err := service.DeleteMap("  "); !errors.Is(err, ErrMapNameRequired) {
		t.Fatalf("DeleteMap(empty) error = %v, want %v", err, ErrMapNameRequired)
	}
	if repository.deleteCalls != 0 {
		t.Fatalf("empty map name caused %d repository calls, want 0", repository.deleteCalls)
	}

	if _, err := service.DeleteMap("missing"); !errors.Is(err, ErrMapNotFound) {
		t.Fatalf("DeleteMap(missing) error = %v, want %v", err, ErrMapNotFound)
	}
}

func TestStartPingAllRejectsEmptyDeviceList(t *testing.T) {
	service := NewService(&fakeStatusRepository{}, &fakeStatusBroadcaster{})

	if _, err := service.StartPingAll(); !errors.Is(err, ErrNoPingTargets) {
		t.Fatalf("StartPingAll() error = %v, want %v", err, ErrNoPingTargets)
	}
}

func TestStartPingAllChecksAndBroadcastsDeviceStatus(t *testing.T) {
	repository := &fakeStatusRepository{
		devices: []entities.DudeDeviceStatus{{
			Name:      "Router Office",
			IPAddress: "192.0.2.1",
		}},
	}
	broadcaster := &fakeStatusBroadcaster{}
	service := NewService(repository, broadcaster)
	service.pingHost = func(ip string) (bool, error) {
		if ip != "192.0.2.1" {
			t.Errorf("ping IP = %q, want 192.0.2.1", ip)
		}
		return true, nil
	}

	job, err := service.StartPingAll()
	if err != nil {
		t.Fatalf("StartPingAll() error = %v", err)
	}
	if !job.Running || job.Total != 1 {
		t.Fatalf("initial ping job = %+v, want running with one target", job)
	}

	deadline := time.Now().Add(time.Second)
	for service.PingAllStatus().Running && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	job = service.PingAllStatus()
	if job.Running || job.Completed != 1 || job.Up != 1 || job.Down != 0 || job.Failed != 0 {
		t.Fatalf("completed ping job = %+v, want one successful UP result", job)
	}
	if repository.calls != 1 || repository.status.Status != "up" {
		t.Fatalf("persisted ping status = (%d calls, %+v), want one UP update", repository.calls, repository.status)
	}
	if broadcaster.calls != 1 || broadcaster.status.Status != "up" {
		t.Fatalf("broadcast ping status = (%d calls, %+v), want one UP update", broadcaster.calls, broadcaster.status)
	}
}

type fakeStatusLogRepository struct {
	fakeStatusRepository
	byIP map[string]*entities.DudeDeviceStatus
	logs []entities.DeviceStatusLog
}

func (r *fakeStatusLogRepository) Upsert(status DeviceStatus) error {
	if err := r.fakeStatusRepository.Upsert(status); err != nil {
		return err
	}
	if r.byIP == nil {
		r.byIP = make(map[string]*entities.DudeDeviceStatus)
	}
	r.byIP[status.IPAddress] = &entities.DudeDeviceStatus{
		ID:        "dev-" + status.IPAddress,
		Name:      status.DeviceName,
		IPAddress: status.IPAddress,
		Status:    status.Status,
	}
	return nil
}

func (r *fakeStatusLogRepository) GetByIP(ipAddress string) (*entities.DudeDeviceStatus, error) {
	if r.byIP == nil {
		return nil, nil
	}
	return r.byIP[ipAddress], nil
}

func (r *fakeStatusLogRepository) AppendStatusLog(entry entities.DeviceStatusLog) error {
	r.logs = append(r.logs, entry)
	return nil
}

func (r *fakeStatusLogRepository) ListStatusLogs(ipAddress string, _ int) ([]entities.DeviceStatusLog, error) {
	return r.logs, nil
}

func TestReceiveStatusLogsTransitionAndAlertsOnlyOnNewDown(t *testing.T) {
	repo := &fakeStatusLogRepository{
		byIP: map[string]*entities.DudeDeviceStatus{
			"10.3.2.79": {ID: "dev-1", Name: "rnd-polije", IPAddress: "10.3.2.79", Status: "up"},
		},
	}
	broadcaster := &fakeStatusBroadcaster{}
	svc := NewService(repo, broadcaster)

	alerts := 0
	svc.alertDown = func(dev DeviceStatus, prev string) bool {
		alerts++
		return true
	}

	// UP -> DOWN should alert once and append log
	if err := svc.ReceiveStatusWithSource(DeviceStatus{DeviceName: "rnd-polije", IPAddress: "10.3.2.79", Status: "down"}, "webhook"); err != nil {
		t.Fatalf("ReceiveStatus down error: %v", err)
	}
	if alerts != 1 || len(repo.logs) != 1 || !repo.logs[0].AlertSent || repo.logs[0].PreviousStatus != "up" {
		t.Fatalf("expected 1 down transition & 1 alert, got alerts=%d logs=%+v", alerts, repo.logs)
	}

	// Repeated DOWN -> DOWN should not alert or spam duplicate log
	if err := svc.ReceiveStatusWithSource(DeviceStatus{DeviceName: "rnd-polije", IPAddress: "10.3.2.79", Status: "down"}, "icmp"); err != nil {
		t.Fatalf("ReceiveStatus repeat down error: %v", err)
	}
	if alerts != 1 || len(repo.logs) != 1 {
		t.Fatalf("expected no duplicate alert/log on repeated down, got alerts=%d logs=%d", alerts, len(repo.logs))
	}

	// DOWN -> UP logs recovery without alert
	if err := svc.ReceiveStatusWithSource(DeviceStatus{DeviceName: "rnd-polije", IPAddress: "10.3.2.79", Status: "up"}, "routeros_ping"); err != nil {
		t.Fatalf("ReceiveStatus recovery error: %v", err)
	}
	if alerts != 1 || len(repo.logs) != 2 || repo.logs[1].NewStatus != "up" || repo.logs[1].AlertSent {
		t.Fatalf("unexpected recovery log state: alerts=%d logs=%+v", alerts, repo.logs)
	}
}

func TestReceiveStatusSkipsAlertOnFirstDiscoveryDown(t *testing.T) {
	repo := &fakeStatusLogRepository{
		byIP: map[string]*entities.DudeDeviceStatus{},
	}
	svc := NewService(repo, &fakeStatusBroadcaster{})

	alerts := 0
	svc.alertDown = func(dev DeviceStatus, prev string) bool {
		alerts++
		return true
	}

	if err := svc.ReceiveStatusWithSource(DeviceStatus{DeviceName: "New Router", IPAddress: "10.9.9.1", Status: "down"}, "webhook"); err != nil {
		t.Fatalf("ReceiveStatus error: %v", err)
	}
	if alerts != 0 {
		t.Fatalf("expected 0 alerts for brand-new device starting down, got %d", alerts)
	}
	if len(repo.logs) != 1 || repo.logs[0].AlertSent || repo.logs[0].NewStatus != "down" {
		t.Fatalf("expected 1 down log with AlertSent=false, got %+v", repo.logs)
	}
}

func TestDispatchNOCDownAlertHonorsCooldownAndRunsAsync(t *testing.T) {
	repo := &fakeStatusLogRepository{
		byIP: map[string]*entities.DudeDeviceStatus{
			"10.3.2.80": {ID: "dev-80", Name: "AP-Utara", IPAddress: "10.3.2.80", Status: "up"},
		},
	}
	svc := NewService(repo, &fakeStatusBroadcaster{})
	svc.alertCooldown = time.Minute

	dispatched := make(chan DeviceStatus, 4)
	svc.alertRunner = func(dev DeviceStatus, prev string) {
		dispatched <- dev
	}

	// First transition UP -> DOWN triggers async alert
	if err := svc.ReceiveStatusWithSource(DeviceStatus{DeviceName: "AP-Utara", IPAddress: "10.3.2.80", Status: "down"}, "webhook"); err != nil {
		t.Fatalf("ReceiveStatus first down error: %v", err)
	}
	select {
	case got := <-dispatched:
		if got.IPAddress != "10.3.2.80" {
			t.Fatalf("unexpected dispatched device: %+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for async NOC alert dispatch")
	}

	// Recover UP then flap DOWN within cooldown -> suppressed
	if err := svc.ReceiveStatusWithSource(DeviceStatus{DeviceName: "AP-Utara", IPAddress: "10.3.2.80", Status: "up"}, "webhook"); err != nil {
		t.Fatalf("ReceiveStatus recovery error: %v", err)
	}
	if err := svc.ReceiveStatusWithSource(DeviceStatus{DeviceName: "AP-Utara", IPAddress: "10.3.2.80", Status: "down"}, "webhook"); err != nil {
		t.Fatalf("ReceiveStatus second down error: %v", err)
	}

	select {
	case got := <-dispatched:
		t.Fatalf("expected cooldown to suppress second alert, but got %+v", got)
	case <-time.After(50 * time.Millisecond):
	}
	if len(repo.logs) != 3 || !repo.logs[0].AlertSent || repo.logs[2].AlertSent {
		t.Fatalf("unexpected logs AlertSent flags: %+v", repo.logs)
	}
}

func TestNormalizeMapName(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"   ", ""},
		{"[Device.NetMaps]", ""},
		{"%map", ""},
		{"MLG-PoP_SDYU", "MLG-PoP_SDYU"},
		{"  MLG-PoP_SDYU , Backup-Map ; Other ", "MLG-PoP_SDYU"},
		{"[Device.NetMaps], Site-Barat", "Site-Barat"},
	}
	for _, tc := range cases {
		if got := normalizeMapName(tc.in); got != tc.want {
			t.Fatalf("normalizeMapName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestReceiveStatusNormalizesAndBroadcastsMapName(t *testing.T) {
	repo := &fakeStatusRepository{}
	broadcaster := &fakeStatusBroadcaster{}
	svc := NewService(repo, broadcaster)

	err := svc.ReceiveStatus(DeviceStatus{
		DeviceName: "ONT-Test",
		IPAddress:  "10.5.10.214",
		Status:     "up",
		MapName:    " Site-Timur , Cadangan ",
	})
	if err != nil {
		t.Fatalf("ReceiveStatus failed: %v", err)
	}
	if repo.status.MapName != "Site-Timur" || broadcaster.status.MapName != "Site-Timur" {
		t.Fatalf("expected MapName=Site-Timur in repo & broadcast, got repo=%q broadcast=%q",
			repo.status.MapName, broadcaster.status.MapName)
	}
}

func TestRouterOSMaxPingDevicesEnv(t *testing.T) {
	t.Setenv("DUDE_ROUTEROS_PING_MAX_DEVICES", "")
	if got := routerOSMaxPingDevices(); got != defaultRouterOSMaxPingDevices {
		t.Fatalf("expected default %d, got %d", defaultRouterOSMaxPingDevices, got)
	}
	t.Setenv("DUDE_ROUTEROS_PING_MAX_DEVICES", "0")
	if got := routerOSMaxPingDevices(); got != 0 {
		t.Fatalf("expected 0, got %d", got)
	}
	t.Setenv("DUDE_ROUTEROS_PING_MAX_DEVICES", "500")
	if got := routerOSMaxPingDevices(); got != 500 {
		t.Fatalf("expected 500, got %d", got)
	}
}

func TestListDownDevicesFiltersByMap(t *testing.T) {
	repo := &fakeStatusRepository{
		devices: []entities.DudeDeviceStatus{
			{ID: "1", Name: "R1", IPAddress: "10.0.0.1", MapName: "Map-A", Status: "down"},
			{ID: "2", Name: "R2", IPAddress: "10.0.0.2", MapName: "Map-A", Status: "up"},
			{ID: "3", Name: "R3", IPAddress: "10.0.0.3", MapName: "Map-B", Status: "offline"},
			{ID: "4", Name: "R4", IPAddress: "10.0.0.4", MapName: "", Status: "down"},
		},
	}
	svc := NewService(repo, &fakeStatusBroadcaster{})

	allDown, err := svc.ListDownDevices("")
	if err != nil {
		t.Fatalf("ListDownDevices('') error = %v", err)
	}
	if len(allDown) != 3 {
		t.Fatalf("expected 3 down devices, got %d", len(allDown))
	}

	mapADown, err := svc.ListDownDevices("Map-A")
	if err != nil {
		t.Fatalf("ListDownDevices('Map-A') error = %v", err)
	}
	if len(mapADown) != 1 || mapADown[0].ID != "1" {
		t.Fatalf("expected device 1 for Map-A, got %+v", mapADown)
	}

	unmappedDown, err := svc.ListDownDevices("__unmapped__")
	if err != nil {
		t.Fatalf("ListDownDevices('__unmapped__') error = %v", err)
	}
	if len(unmappedDown) != 1 || unmappedDown[0].ID != "4" {
		t.Fatalf("expected device 4 for __unmapped__, got %+v", unmappedDown)
	}
}
