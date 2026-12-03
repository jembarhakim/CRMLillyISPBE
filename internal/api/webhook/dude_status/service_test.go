package dude_status

import (
	"errors"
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
	imported    []entities.DudeDeviceStatus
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

func (r *fakeStatusRepository) UpdateDetails(_ string, _ UpdateDeviceDetailsRequest) (entities.DudeDeviceStatus, error) {
	r.updateCalls++
	return entities.DudeDeviceStatus{}, r.err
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
