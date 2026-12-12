package incidents

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"skripsi-be/internal/models/entities"
	"skripsi-be/internal/notifications"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Service struct {
	db *gorm.DB
}

func NewService(db *gorm.DB) *Service {
	return &Service{db: db}
}

type IncidentInput struct {
	Title          string   `json:"title"`
	RootNodeID     *string  `json:"root_node_id"`
	AreaID         *string  `json:"area_id"`
	MapName        *string  `json:"map_name"`
	Severity       string   `json:"severity"`
	AffectedCount  int      `json:"affected_count"`
	ETAAt          *string  `json:"eta_at"`
	PublicMessage  *string  `json:"public_message"`
	CenterLat      *float64 `json:"center_lat"`
	CenterLng      *float64 `json:"center_lng"`
	RadiusMeters   int      `json:"radius_meters"`
	CreateTicket   bool     `json:"create_ticket"`
	BroadcastWA    bool     `json:"broadcast_wa"`
	Status         string   `json:"status"`
	AffectedPhones []string `json:"affected_phones,omitempty"`
}

type IncidentDetail struct {
	entities.MassIncident
	RootNodeName string                          `json:"root_node_name,omitempty"`
	AreaName     string                          `json:"area_name,omitempty"`
	AffectedList []entities.MassIncidentAffected `json:"affected_list,omitempty"`
}

type DetectOptions struct {
	Threshold     int `json:"threshold"`
	WindowMinutes int `json:"window_minutes"`
}

type DetectReport struct {
	CreatedCount  int                     `json:"created_count"`
	ResolvedCount int                     `json:"resolved_count"`
	Created       []entities.MassIncident `json:"created"`
	ResolvedIDs   []string                `json:"resolved_ids"`
}

func parseFlexibleETA(raw *string) (*time.Time, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil, nil
	}
	v := strings.TrimSpace(*raw)
	layouts := []string{
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02T15:04",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, v, time.Local); err == nil {
			return &t, nil
		}
	}
	return nil, errors.New("format eta_at tidak valid (gunakan ISO8601 atau YYYY-MM-DD HH:MM)")
}

func ShouldTriggerMassIncident(downCount, threshold int) bool {
	if threshold <= 0 {
		threshold = 5
	}
	return downCount >= threshold
}

func ShouldAutoResolveIncident(totalAffected, recoveredCount int) bool {
	if totalAffected <= 0 {
		return false
	}
	return float64(recoveredCount)/float64(totalAffected) >= 0.8
}

func (s *Service) ListIncidents(statusFilter string) ([]IncidentDetail, error) {
	q := s.db.Model(&entities.MassIncident{})
	if sf := strings.ToLower(strings.TrimSpace(statusFilter)); sf != "" && sf != "all" {
		q = q.Where("status = ?", sf)
	}
	var rows []entities.MassIncident
	if err := q.Order("CASE WHEN status IN ('active','investigating') THEN 0 ELSE 1 END, detected_at DESC").Find(&rows).Error; err != nil {
		return nil, err
	}

	nodeNames := map[string]string{}
	var nodes []entities.TopologyNode
	_ = s.db.Select("id, name, code").Find(&nodes).Error
	for _, n := range nodes {
		nodeNames[n.ID] = fmt.Sprintf("%s (%s)", n.Name, n.Code)
	}

	areaNames := map[string]string{}
	var areas []entities.Areas
	_ = s.db.Select("id, name_city, name_subdistrict").Find(&areas).Error
	for _, a := range areas {
		areaNames[a.ID] = strings.TrimSpace(a.NameSubdistrict + " - " + a.NameCity)
	}

	out := make([]IncidentDetail, 0, len(rows))
	for _, inc := range rows {
		det := IncidentDetail{MassIncident: inc}
		if inc.RootNodeID != nil {
			det.RootNodeName = nodeNames[*inc.RootNodeID]
		}
		if inc.AreaID != nil {
			det.AreaName = areaNames[*inc.AreaID]
		}
		out = append(out, det)
	}
	return out, nil
}

func (s *Service) GetIncident(id string) (*IncidentDetail, error) {
	var inc entities.MassIncident
	if err := s.db.Where("id = ?", id).First(&inc).Error; err != nil {
		return nil, err
	}
	var affected []entities.MassIncidentAffected
	_ = s.db.Where("incident_id = ?", id).Order("detected_at ASC").Find(&affected).Error
	return &IncidentDetail{
		MassIncident: inc,
		AffectedList: affected,
	}, nil
}

func (s *Service) CreateIncident(in IncidentInput, actorID string) (*entities.MassIncident, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return nil, errors.New("judul insiden wajib diisi")
	}
	eta, err := parseFlexibleETA(in.ETAAt)
	if err != nil {
		return nil, err
	}
	inc := entities.MassIncident{
		ID:            uuid.New().String(),
		Title:         title,
		RootNodeID:    trimStrPtr(in.RootNodeID),
		AreaID:        trimStrPtr(in.AreaID),
		MapName:       trimStrPtr(in.MapName),
		Status:        defaultStr(in.Status, "active"),
		Severity:      defaultStr(in.Severity, "major"),
		AffectedCount: in.AffectedCount,
		ETAAt:         eta,
		PublicMessage: trimStrPtr(in.PublicMessage),
		CenterLat:     in.CenterLat,
		CenterLng:     in.CenterLng,
		RadiusMeters:  in.RadiusMeters,
		DetectedAt:    time.Now(),
		CreatedBy:     &actorID,
	}
	if err := s.db.Create(&inc).Error; err != nil {
		return nil, err
	}
	if in.CreateTicket {
		if tid := s.createMasterTicketForIncident(&inc); tid != nil {
			inc.MasterTicketID = tid
			_ = s.db.Model(&entities.MassIncident{}).Where("id = ?", inc.ID).Update("master_ticket_id", *tid).Error
		}
	}
	if in.BroadcastWA {
		_, _ = s.BroadcastIncident(inc.ID)
	}
	return &inc, nil
}

func (s *Service) UpdateIncident(id string, in IncidentInput) (*entities.MassIncident, error) {
	var inc entities.MassIncident
	if err := s.db.Where("id = ?", id).First(&inc).Error; err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Title) != "" {
		inc.Title = strings.TrimSpace(in.Title)
	}
	if st := strings.ToLower(strings.TrimSpace(in.Status)); st != "" {
		inc.Status = st
		if st == "resolved" && inc.ResolvedAt == nil {
			now := time.Now()
			inc.ResolvedAt = &now
		}
	}
	if sev := strings.ToLower(strings.TrimSpace(in.Severity)); sev != "" {
		inc.Severity = sev
	}
	if in.ETAAt != nil {
		if strings.TrimSpace(*in.ETAAt) == "" {
			inc.ETAAt = nil
		} else {
			eta, err := parseFlexibleETA(in.ETAAt)
			if err != nil {
				return nil, err
			}
			inc.ETAAt = eta
		}
	}
	if in.PublicMessage != nil {
		inc.PublicMessage = trimStrPtr(in.PublicMessage)
	}
	if in.RootNodeID != nil {
		inc.RootNodeID = trimStrPtr(in.RootNodeID)
	}
	if in.AreaID != nil {
		inc.AreaID = trimStrPtr(in.AreaID)
	}
	if in.CenterLat != nil {
		inc.CenterLat = in.CenterLat
	}
	if in.CenterLng != nil {
		inc.CenterLng = in.CenterLng
	}
	if in.RadiusMeters > 0 {
		inc.RadiusMeters = in.RadiusMeters
	}
	if err := s.db.Save(&inc).Error; err != nil {
		return nil, err
	}
	return &inc, nil
}

func (s *Service) ResolveIncident(id string) (*entities.MassIncident, error) {
	var inc entities.MassIncident
	if err := s.db.Where("id = ?", id).First(&inc).Error; err != nil {
		return nil, err
	}
	now := time.Now()
	inc.Status = "resolved"
	inc.ResolvedAt = &now
	if err := s.db.Save(&inc).Error; err != nil {
		return nil, err
	}
	_ = s.db.Model(&entities.MassIncidentAffected{}).
		Where("incident_id = ? AND status = ?", id, "down").
		Updates(map[string]any{"status": "recovered", "recovered_at": now}).Error
	if inc.MasterTicketID != nil {
		_ = s.db.Model(&entities.TroubleTicket{}).
			Where("id = ?", *inc.MasterTicketID).
			Updates(map[string]any{"status": "finished", "wo_stage": "completed"}).Error
	}
	return &inc, nil
}

func (s *Service) BroadcastIncident(id string) (int, error) {
	var inc entities.MassIncident
	if err := s.db.Where("id = ?", id).First(&inc).Error; err != nil {
		return 0, err
	}
	etaText := "sedang diperkirakan oleh tim teknis"
	if inc.ETAAt != nil {
		etaText = inc.ETAAt.Format("02 Jan 2006 15:04 WIB")
	}
	pubMsg := ""
	if inc.PublicMessage != nil && *inc.PublicMessage != "" {
		pubMsg = "\nInfo: " + *inc.PublicMessage
	}
	text := fmt.Sprintf("📢 [PEMBERITAHUAN GANGGUAN JARINGAN]\n%s\nEstimasi Selesai (ETA): %s%s\nMohon maaf atas ketidaknyamanannya, tim kami sedang menangani.", inc.Title, etaText, pubMsg)

	var custIDs []string
	_ = s.db.Model(&entities.MassIncidentAffected{}).
		Where("incident_id = ? AND customer_id IS NOT NULL AND customer_id <> ''", id).
		Pluck("customer_id", &custIDs).Error

	var phones []string
	if len(custIDs) > 0 {
		_ = s.db.Table("customer").Where("id IN ? AND phone <> ''", custIDs).Pluck("phone", &phones).Error
	} else if inc.AreaID != nil && *inc.AreaID != "" {
		_ = s.db.Table("customer").Where("area_id = ? AND deleted_at IS NULL AND phone <> ''", *inc.AreaID).Limit(200).Pluck("phone", &phones).Error
	}

	queued := 0
	if !strings.EqualFold(strings.TrimSpace(os.Getenv("NOC_ALERT_ENABLED")), "false") {
		notif := notifications.NewService(s.db)
		for _, ph := range phones {
			dedup := fmt.Sprintf("mass-inc:%s:%s", id, strings.TrimSpace(ph))
			if err := notif.EnqueueRaw(strings.TrimSpace(ph), text, "mass_incident_broadcast", dedup); err == nil {
				queued++
			}
		}
	}
	now := time.Now()
	_ = s.db.Model(&entities.MassIncident{}).Where("id = ?", id).Update("broadcast_sent_at", now).Error
	return queued, nil
}

func (s *Service) createMasterTicketForIncident(inc *entities.MassIncident) *uint64 {
	var custID string
	if inc.AreaID != nil && *inc.AreaID != "" {
		_ = s.db.Table("customer").Where("area_id = ? AND deleted_at IS NULL", *inc.AreaID).Select("id").Limit(1).Scan(&custID).Error
	}
	if custID == "" {
		_ = s.db.Table("customer").Where("deleted_at IS NULL").Select("id").Limit(1).Scan(&custID).Error
	}
	if custID == "" {
		return nil
	}
	desc := fmt.Sprintf("Tiket induk insiden massal otomatis: %s (Terdampak: %d perangkat/pelanggan)", inc.Title, inc.AffectedCount)
	var nocRoleID string
	_ = s.db.Table("roles").Where("UPPER(TRIM(name)) IN ('NOC','CUSTOMER_SERVICE','SUPERADMIN')").
		Order("FIELD(UPPER(TRIM(name)), 'NOC', 'CUSTOMER_SERVICE', 'SUPERADMIN')").
		Select("id").Limit(1).Scan(&nocRoleID).Error

	now := time.Now()
	ticket := entities.TroubleTicket{
		CustomerID:       custID,
		Title:            "[INSIDEN MASSAL] " + inc.Title,
		Description:      &desc,
		Status:           "ongoing",
		ClassificationID: "gangguan",
		CurrentAssignee:  nocRoleID,
		WOStage:          "assigned",
		Priority:         "critical",
		Accumulation:     inc.AffectedCount,
		CreatedAt:        &now,
		UpdatedAt:        &now,
	}
	tx := s.db
	if nocRoleID == "" {
		tx = tx.Omit("CurrentAssignee")
	}
	if err := tx.Create(&ticket).Error; err != nil {
		return nil
	}
	return &ticket.ID
}

// DetectAndProcess inspects recently down Dude/Netwatch devices grouped by map_name
// and auto-creates or auto-resolves MassIncidents (NET-08).
func (s *Service) DetectAndProcess(opts DetectOptions) (*DetectReport, error) {
	if opts.Threshold <= 0 {
		opts.Threshold = 5
	}
	if opts.WindowMinutes <= 0 {
		opts.WindowMinutes = 10
	}
	report := &DetectReport{
		Created:     make([]entities.MassIncident, 0),
		ResolvedIDs: make([]string, 0),
	}
	cutoff := time.Now().Add(-time.Duration(opts.WindowMinutes) * time.Minute)

	type groupRow struct {
		MapName string
		Cnt     int
		AvgLat  *float64
		AvgLng  *float64
	}
	var groups []groupRow
	if err := s.db.Model(&entities.DudeDeviceStatus{}).
		Select("COALESCE(NULLIF(map_name,''), 'default') AS map_name, COUNT(*) AS cnt, AVG(latitude) AS avg_lat, AVG(longitude) AS avg_lng").
		Where("LOWER(status) IN ? AND COALESCE(last_down_at, last_seen, updated_at) >= ?", []string{"down", "offline"}, cutoff).
		Group("COALESCE(NULLIF(map_name,''), 'default')").
		Having("COUNT(*) >= ?", opts.Threshold).
		Scan(&groups).Error; err != nil {
		return nil, err
	}

	for _, g := range groups {
		var existing int64
		_ = s.db.Model(&entities.MassIncident{}).
			Where("map_name = ? AND status IN ?", g.MapName, []string{"active", "investigating"}).
			Count(&existing).Error
		if existing > 0 {
			continue
		}
		var devices []entities.DudeDeviceStatus
		_ = s.db.Where("COALESCE(NULLIF(map_name,''), 'default') = ? AND LOWER(status) IN ? AND COALESCE(last_down_at, last_seen, updated_at) >= ?",
			g.MapName, []string{"down", "offline"}, cutoff).Find(&devices).Error

		title := fmt.Sprintf("Gangguan Massal Cluster %s (%d perangkat offline)", g.MapName, len(devices))
		pubMsg := fmt.Sprintf("Terdeteksi %d perangkat down secara bersamaan pada cluster %s. Tim NOC sedang melakukan pengecekan.", len(devices), g.MapName)
		mn := g.MapName
		inc := entities.MassIncident{
			ID:            uuid.New().String(),
			Title:         title,
			MapName:       &mn,
			Status:        "active",
			Severity:      "critical",
			AffectedCount: len(devices),
			PublicMessage: &pubMsg,
			CenterLat:     g.AvgLat,
			CenterLng:     g.AvgLng,
			RadiusMeters:  450,
			DetectedAt:    time.Now(),
			AutoDetected:  true,
		}
		if err := s.db.Create(&inc).Error; err != nil {
			return nil, err
		}
		for _, dev := range devices {
			ip := dev.IPAddress
			dn := dev.DisplayName
			if dn == "" {
				dn = dev.Name
			}
			_ = s.db.Create(&entities.MassIncidentAffected{
				ID:         uuid.New().String(),
				IncidentID: inc.ID,
				DeviceIP:   &ip,
				DeviceName: &dn,
				Status:     "down",
				DetectedAt: time.Now(),
			}).Error
		}
		if tid := s.createMasterTicketForIncident(&inc); tid != nil {
			inc.MasterTicketID = tid
			_ = s.db.Model(&entities.MassIncident{}).Where("id = ?", inc.ID).Update("master_ticket_id", *tid).Error
		}
		_, _ = s.BroadcastIncident(inc.ID)
		report.Created = append(report.Created, inc)
		report.CreatedCount++
	}

	// Check auto-resolve for active auto-detected incidents
	var activeAuto []entities.MassIncident
	_ = s.db.Where("auto_detected = ? AND status IN ?", true, []string{"active", "investigating"}).Find(&activeAuto).Error
	for _, inc := range activeAuto {
		var affected []entities.MassIncidentAffected
		_ = s.db.Where("incident_id = ?", inc.ID).Find(&affected).Error
		if len(affected) == 0 {
			continue
		}
		ips := make([]string, 0, len(affected))
		for _, a := range affected {
			if a.DeviceIP != nil && *a.DeviceIP != "" {
				ips = append(ips, *a.DeviceIP)
			}
		}
		if len(ips) == 0 {
			continue
		}
		var upCount int64
		_ = s.db.Model(&entities.DudeDeviceStatus{}).
			Where("ip_address IN ? AND LOWER(status) IN ?", ips, []string{"up", "online"}).
			Count(&upCount).Error
		if ShouldAutoResolveIncident(len(ips), int(upCount)) {
			if _, err := s.ResolveIncident(inc.ID); err == nil {
				report.ResolvedCount++
				report.ResolvedIDs = append(report.ResolvedIDs, inc.ID)
			}
		}
	}

	return report, nil
}

// GetCustomerActiveOutages returns active/investigating outages relevant to an authenticated customer (NET-09).
func (s *Service) GetCustomerActiveOutages(customerID string) ([]entities.MassIncident, error) {
	var cust entities.Customer
	_ = s.db.Where("id = ?", customerID).First(&cust).Error

	var odpIDs []string
	_ = s.db.Model(&entities.CustomerService{}).
		Where("customer_id = ? AND odp_node_id IS NOT NULL AND odp_node_id <> ''", customerID).
		Pluck("odp_node_id", &odpIDs).Error

	var directIncidentIDs []string
	_ = s.db.Model(&entities.MassIncidentAffected{}).
		Where("customer_id = ? AND status = ?", customerID, "down").
		Pluck("incident_id", &directIncidentIDs).Error

	var allActive []entities.MassIncident
	if err := s.db.Where("status IN ?", []string{"active", "investigating"}).
		Order("detected_at DESC").Find(&allActive).Error; err != nil {
		return nil, err
	}

	directSet := make(map[string]bool, len(directIncidentIDs))
	for _, id := range directIncidentIDs {
		directSet[id] = true
	}
	odpSet := make(map[string]bool, len(odpIDs))
	for _, oid := range odpIDs {
		odpSet[oid] = true
	}

	matched := make([]entities.MassIncident, 0)
	for _, inc := range allActive {
		if directSet[inc.ID] {
			matched = append(matched, inc)
			continue
		}
		if inc.AreaID != nil && *inc.AreaID != "" && *inc.AreaID == cust.AreaID {
			matched = append(matched, inc)
			continue
		}
		if inc.RootNodeID != nil && *inc.RootNodeID != "" && odpSet[*inc.RootNodeID] {
			matched = append(matched, inc)
			continue
		}
		if (inc.AreaID == nil || *inc.AreaID == "") && (inc.RootNodeID == nil || *inc.RootNodeID == "") {
			// Global announcement outage
			matched = append(matched, inc)
		}
	}
	return matched, nil
}

// EvaluateMassIncidents is exported for background workers (NET-08).
func EvaluateMassIncidents(db *gorm.DB, threshold, windowMinutes int) (int, int, error) {
	rep, err := NewService(db).DetectAndProcess(DetectOptions{Threshold: threshold, WindowMinutes: windowMinutes})
	if err != nil {
		return 0, 0, err
	}
	return rep.CreatedCount, rep.ResolvedCount, nil
}

func trimStrPtr(p *string) *string {
	if p == nil {
		return nil
	}
	v := strings.TrimSpace(*p)
	if v == "" {
		return nil
	}
	return &v
}

func defaultStr(v, fb string) string {
	s := strings.ToLower(strings.TrimSpace(v))
	if s == "" {
		return fb
	}
	return s
}
