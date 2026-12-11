package ticketapi

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"skripsi-be/internal/audit"
	"skripsi-be/internal/helpers"
	"skripsi-be/internal/models/entities"
	"skripsi-be/internal/notifications"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

var allowedWOStageTransitions = map[string][]string{
	"open":        {"accepted", "otw", "in_progress"},
	"accepted":    {"otw", "in_progress", "rejected"},
	"otw":         {"in_progress", "completed", "rejected"},
	"in_progress": {"completed", "rejected"},
	"completed":   {"verified", "rejected"},
	"rejected":    {"accepted", "otw", "in_progress", "completed"},
	"verified":    {},
}

// NormalizeWOStage converts empty/legacy stage strings to "open".
func NormalizeWOStage(stage string) string {
	s := strings.ToLower(strings.TrimSpace(stage))
	if s == "" {
		return "open"
	}
	return s
}

// ValidateWOStageTransition enforces the formal work-order state machine (WO-05).
func ValidateWOStageTransition(from, to string) error {
	fromNorm := NormalizeWOStage(from)
	toNorm := strings.ToLower(strings.TrimSpace(to))
	if toNorm == "" {
		return fmt.Errorf("status work order tujuan wajib diisi")
	}
	if fromNorm == "verified" {
		return fmt.Errorf("work order sudah diverifikasi dan dikunci (verified)")
	}
	if fromNorm == toNorm {
		return nil
	}
	allowed, ok := allowedWOStageTransitions[fromNorm]
	if !ok {
		return fmt.Errorf("status asal tidak dikenal: %s", from)
	}
	for _, candidate := range allowed {
		if candidate == toNorm {
			return nil
		}
	}
	return fmt.Errorf("transisi status work order dari '%s' ke '%s' tidak diizinkan", fromNorm, toNorm)
}

// ValidateOpticalPower ensures optical attenuation is within realistic FTTH dBm bounds (WO-06).
func ValidateOpticalPower(dbm float64) error {
	if dbm < -45.0 || dbm > 5.0 {
		return fmt.Errorf("nilai redaman optik (dBm) harus antara -45.0 sampai +5.0 dBm")
	}
	return nil
}

// ValidateGPSCoords checks valid lat/lng ranges and rejects null-island (0,0) (WO-06).
func ValidateGPSCoords(lat, lng float64) error {
	if lat < -90 || lat > 90 || lng < -180 || lng > 180 {
		return fmt.Errorf("koordinat GPS tidak valid (lat: %.6f, lng: %.6f)", lat, lng)
	}
	if lat == 0 && lng == 0 {
		return fmt.Errorf("koordinat GPS tidak boleh (0, 0)")
	}
	return nil
}

// DecodeSignatureDataURL validates a PNG base64 data URL and returns decoded image bytes (WO-07).
func DecodeSignatureDataURL(dataURL string) ([]byte, error) {
	trimmed := strings.TrimSpace(dataURL)
	const prefix = "data:image/png;base64,"
	if !strings.HasPrefix(trimmed, prefix) {
		return nil, fmt.Errorf("tanda tangan harus berformat PNG base64 (data:image/png;base64,...)")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(trimmed, prefix))
	if err != nil {
		return nil, fmt.Errorf("data base64 tanda tangan tidak valid: %w", err)
	}
	if len(raw) == 0 || len(raw) > 1024*1024 {
		return nil, fmt.Errorf("ukuran gambar tanda tangan harus antara 1 byte dan 1 MB")
	}
	pngMagic := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}
	if len(raw) < len(pngMagic) || !bytes.Equal(raw[:len(pngMagic)], pngMagic) {
		return nil, fmt.Errorf("file tanda tangan bukan PNG valid")
	}
	return raw, nil
}

func parseFlexibleDateTime(raw string) (*time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	layouts := []string{
		time.RFC3339,
		"2006-01-02T15:04:05.000",
		"2006-01-02T15:04:05",
		"2006-01-02T15:04",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if parsed, err := time.ParseInLocation(layout, trimmed, time.Local); err == nil {
			return &parsed, nil
		}
	}
	return nil, fmt.Errorf("format waktu tidak valid: %s", raw)
}

func findScheduleConflicts(db *gorm.DB, technicianID string, scheduledAt time.Time, excludeTicketID uint64) ([]entities.TroubleTicket, error) {
	windowStart := scheduledAt.Add(-2 * time.Hour)
	windowEnd := scheduledAt.Add(2 * time.Hour)
	var conflicts []entities.TroubleTicket
	q := db.Where("assigned_to = ? AND status NOT IN ? AND wo_stage NOT IN ?",
		technicianID, []string{"finished", "closed", "resolved"}, []string{"verified", "completed"}).
		Where("scheduled_at IS NOT NULL AND scheduled_at BETWEEN ? AND ?", windowStart, windowEnd)
	if excludeTicketID > 0 {
		q = q.Where("id <> ?", excludeTicketID)
	}
	if err := q.Order("scheduled_at ASC").Find(&conflicts).Error; err != nil {
		return nil, err
	}
	return conflicts, nil
}

// AvailableTechnicians handles GET /api/tickets/technicians/available (WO-03).
func (h *Handler) AvailableTechnicians(c *fiber.Ctx) error {
	areaID := strings.TrimSpace(c.Query("area_id"))
	schedRaw := strings.TrimSpace(c.Query("scheduled_at"))
	excludeID, _ := strconv.ParseUint(strings.TrimSpace(c.Query("exclude_ticket_id")), 10, 64)

	scheduledAt, err := parseFlexibleDateTime(schedRaw)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, err.Error(), nil)
	}

	db := h.svc.repo.DB
	type techRow struct {
		ID         string  `json:"id"`
		Name       string  `json:"name"`
		Email      string  `json:"email"`
		Phone      string  `json:"phone"`
		WorkAreaID *string `json:"work_area_id"`
	}
	var techs []techRow
	q := db.Table("users u").
		Select("u.id, u.name, u.email, u.phone, u.work_area_id").
		Joins("JOIN roles r ON r.id = u.role_id").
		Where("UPPER(r.name) = ?", "TECHNICIAN")
	if areaID != "" {
		q = q.Where("u.work_area_id = ? OR u.work_area_id IS NULL OR u.work_area_id = ''", areaID)
	}
	if err := q.Order("u.name ASC").Scan(&techs).Error; err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, "Gagal memuat daftar teknisi", nil)
	}

	type techAvailability struct {
		techRow
		AreaMatch       bool                     `json:"area_match"`
		ActiveWOCount   int64                    `json:"active_wo_count"`
		HasConflict     bool                     `json:"has_conflict"`
		ConflictTickets []entities.TroubleTicket `json:"conflict_tickets,omitempty"`
	}

	out := make([]techAvailability, 0, len(techs))
	for _, tech := range techs {
		var activeCount int64
		_ = db.Model(&entities.TroubleTicket{}).
			Where("assigned_to = ? AND status NOT IN ? AND wo_stage <> ?", tech.ID, []string{"finished", "closed", "resolved"}, "verified").
			Count(&activeCount).Error

		var conflicts []entities.TroubleTicket
		if scheduledAt != nil {
			conflicts, _ = findScheduleConflicts(db, tech.ID, *scheduledAt, excludeID)
		}
		areaMatch := areaID == "" || (tech.WorkAreaID != nil && strings.TrimSpace(*tech.WorkAreaID) == areaID)
		out = append(out, techAvailability{
			techRow:         tech,
			AreaMatch:       areaMatch,
			ActiveWOCount:   activeCount,
			HasConflict:     len(conflicts) > 0,
			ConflictTickets: conflicts,
		})
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Daftar ketersediaan teknisi", out)
}

// AssignMember handles POST /api/tickets/:id/assign-member (WO-03).
func (h *Handler) AssignMember(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "ID tiket tidak valid", nil)
	}
	var req struct {
		TechnicianID string `json:"technician_id"`
		ScheduledAt  string `json:"scheduled_at"`
		Force        bool   `json:"force"`
		Reason       string `json:"reason"`
	}
	if err := c.BodyParser(&req); err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Body request tidak valid", nil)
	}
	req.TechnicianID = strings.TrimSpace(req.TechnicianID)
	if req.TechnicianID == "" {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "technician_id wajib diisi", nil)
	}

	scheduledAt, err := parseFlexibleDateTime(req.ScheduledAt)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, err.Error(), nil)
	}

	db := h.svc.repo.DB
	t, err := h.svc.repo.ByID(id)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusNotFound, false, "Tiket tidak ditemukan", nil)
	}
	if t.IsLocked {
		return helpers.ResponseUtils(c, http.StatusConflict, false, "Work order sudah diverifikasi dan dikunci", nil)
	}

	if scheduledAt != nil && !req.Force {
		conflicts, cerr := findScheduleConflicts(db, req.TechnicianID, *scheduledAt, id)
		if cerr == nil && len(conflicts) > 0 {
			return helpers.ResponseUtils(c, http.StatusConflict, false,
				fmt.Sprintf("Teknisi memiliki %d jadwal aktif lain pada rentang waktu ±2 jam", len(conflicts)),
				fiber.Map{"conflicts": conflicts})
		}
	}

	action := "assign"
	var fromTech *string
	if t.AssignedTo != nil && strings.TrimSpace(*t.AssignedTo) != "" {
		prev := *t.AssignedTo
		fromTech = &prev
		if prev != req.TechnicianID {
			action = "reassign"
		}
	}

	techRoleID, err := h.svc.repo.RoleIDByName(string(entities.AssignTech))
	if err == nil && techRoleID != "" {
		t.CurrentAssignee = techRoleID
	}
	t.AssignedTo = &req.TechnicianID
	if scheduledAt != nil {
		t.ScheduledAt = scheduledAt
	}
	if strings.EqualFold(t.Status, "unfinished") {
		t.Status = "ongoing"
	}
	if NormalizeWOStage(t.WOStage) == "open" {
		t.WOStage = "accepted"
	}

	if err := db.Save(t).Error; err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, "Gagal menugaskan teknisi", nil)
	}

	actorID, _ := c.Locals("user_id").(string)
	toTech := req.TechnicianID
	_ = db.Create(&entities.WorkOrderAssignmentLog{
		TicketID:         id,
		Action:           action,
		FromTechnicianID: fromTech,
		ToTechnicianID:   &toTech,
		ActorID:          actorID,
		Reason:           strings.TrimSpace(req.Reason),
	}).Error

	notifications.QueueTicketAccepted(db, t, req.TechnicianID)
	audit.RecordFromCtx(db, c, audit.ActionUpdate, audit.EntityWorkOrder, fmt.Sprintf("%d", id),
		map[string]any{"assigned_to": fromTech},
		map[string]any{"assigned_to": req.TechnicianID, "scheduled_at": t.ScheduledAt},
		map[string]any{"operation": "wo_" + action})

	return helpers.ResponseUtils(c, http.StatusOK, true, "Teknisi berhasil ditugaskan ke work order", t)
}

// RejectTicket handles POST /api/tickets/:id/reject (WO-03).
func (h *Handler) RejectTicket(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "ID tiket tidak valid", nil)
	}
	var req struct {
		Reason string `json:"reason"`
	}
	if err := c.BodyParser(&req); err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Body request tidak valid", nil)
	}
	req.Reason = strings.TrimSpace(req.Reason)
	if req.Reason == "" {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Alasan penolakan tugas wajib diisi", nil)
	}

	db := h.svc.repo.DB
	t, err := h.svc.repo.ByID(id)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusNotFound, false, "Tiket tidak ditemukan", nil)
	}
	if t.IsLocked {
		return helpers.ResponseUtils(c, http.StatusConflict, false, "Work order sudah diverifikasi dan dikunci", nil)
	}

	prevStage := NormalizeWOStage(t.WOStage)
	prevTech := t.AssignedTo
	actorID, _ := c.Locals("user_id").(string)

	csRoleID, _ := h.svc.repo.RoleIDByName(string(entities.AssignCS))
	if csRoleID != "" {
		t.CurrentAssignee = csRoleID
	}
	t.AssignedTo = nil
	t.WOStage = "open"
	t.Status = "unfinished"
	t.RejectionReason = &req.Reason
	if err := db.Save(t).Error; err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, "Gagal menolak tugas work order", nil)
	}

	_ = db.Create(&entities.WorkOrderAssignmentLog{
		TicketID:         id,
		Action:           "reject",
		FromTechnicianID: prevTech,
		ActorID:          actorID,
		Reason:           req.Reason,
	}).Error
	_ = db.Create(&entities.WorkOrderStatusLog{
		TicketID:   id,
		FromStatus: prevStage,
		ToStatus:   "open",
		ChangedBy:  actorID,
		Reason:     "Teknisi menolak tugas: " + req.Reason,
	}).Error

	go func(ticket *entities.TroubleTicket, reason string) {
		_ = h.svc.telegramService.SendTicketNotification("CUSTOMER SERVICE", ticket, "Teknisi Menolak Tugas: "+reason)
	}(t, req.Reason)

	audit.RecordFromCtx(db, c, audit.ActionUpdate, audit.EntityWorkOrder, fmt.Sprintf("%d", id),
		map[string]any{"assigned_to": prevTech, "wo_stage": prevStage},
		map[string]any{"assigned_to": nil, "wo_stage": "open", "reason": req.Reason},
		map[string]any{"operation": "wo_tech_reject"})

	return helpers.ResponseUtils(c, http.StatusOK, true, "Tugas work order ditolak dan dikembalikan ke antrean", t)
}

// GetAssignmentLogs handles GET /api/tickets/:id/assignment-logs (WO-03).
func (h *Handler) GetAssignmentLogs(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "ID tiket tidak valid", nil)
	}
	var logs []entities.WorkOrderAssignmentLog
	if err := h.svc.repo.DB.Where("ticket_id = ?", id).Order("created_at DESC").Find(&logs).Error; err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, "Gagal memuat riwayat penugasan", nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Riwayat penugasan work order", logs)
}

// UpdateWOStatus handles POST /api/tickets/:id/wo-status (WO-05).
func (h *Handler) UpdateWOStatus(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "ID tiket tidak valid", nil)
	}
	var req struct {
		Stage     string   `json:"stage"`
		Latitude  *float64 `json:"latitude"`
		Longitude *float64 `json:"longitude"`
		Reason    string   `json:"reason"`
	}
	if err := c.BodyParser(&req); err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Body request tidak valid", nil)
	}
	if req.Latitude != nil && req.Longitude != nil {
		if err := ValidateGPSCoords(*req.Latitude, *req.Longitude); err != nil {
			return helpers.ResponseUtils(c, http.StatusBadRequest, false, err.Error(), nil)
		}
	}

	db := h.svc.repo.DB
	t, err := h.svc.repo.ByID(id)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusNotFound, false, "Tiket tidak ditemukan", nil)
	}
	if t.IsLocked {
		return helpers.ResponseUtils(c, http.StatusConflict, false, "Work order sudah diverifikasi dan dikunci; status tidak dapat diubah", nil)
	}

	fromStage := NormalizeWOStage(t.WOStage)
	toStage := strings.ToLower(strings.TrimSpace(req.Stage))
	if err := ValidateWOStageTransition(fromStage, toStage); err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, err.Error(), nil)
	}

	actorID, _ := c.Locals("user_id").(string)
	t.WOStage = toStage
	if t.AssignedTo == nil || strings.TrimSpace(*t.AssignedTo) == "" {
		t.AssignedTo = &actorID
	}
	switch toStage {
	case "accepted", "otw", "in_progress":
		t.Status = "ongoing"
	case "completed":
		t.Status = "finished"
		done := true
		t.TechnicianCompleted = &done
	}
	if req.Latitude != nil && req.Longitude != nil {
		t.ReportLatitude = req.Latitude
		t.ReportLongitude = req.Longitude
	}

	if err := db.Save(t).Error; err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, "Gagal memperbarui status work order", nil)
	}

	_ = db.Create(&entities.WorkOrderStatusLog{
		TicketID:   id,
		FromStatus: fromStage,
		ToStatus:   toStage,
		ChangedBy:  actorID,
		Reason:     strings.TrimSpace(req.Reason),
		Latitude:   req.Latitude,
		Longitude:  req.Longitude,
	}).Error

	switch toStage {
	case "accepted":
		notifications.QueueTicketAccepted(db, t, actorID)
	case "otw":
		notifications.QueueTicketOTW(db, t, actorID)
	case "completed":
		notifications.QueueTicketCompleted(db, t, "work_order_completed")
	}

	audit.RecordFromCtx(db, c, audit.ActionUpdate, audit.EntityWorkOrder, fmt.Sprintf("%d", id),
		map[string]any{"wo_stage": fromStage},
		map[string]any{"wo_stage": toStage, "latitude": req.Latitude, "longitude": req.Longitude},
		map[string]any{"operation": "wo_stage_transition"})

	return helpers.ResponseUtils(c, http.StatusOK, true, "Status work order berhasil diperbarui", t)
}

// GetWOStatusLogs handles GET /api/tickets/:id/wo-status-logs (WO-05).
func (h *Handler) GetWOStatusLogs(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "ID tiket tidak valid", nil)
	}
	var logs []entities.WorkOrderStatusLog
	if err := h.svc.repo.DB.Where("ticket_id = ?", id).Order("created_at ASC").Find(&logs).Error; err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, "Gagal memuat log status work order", nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Riwayat status work order", logs)
}

// SubmitFieldReport handles POST /api/tickets/:id/field-report (WO-06).
func (h *Handler) SubmitFieldReport(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "ID tiket tidak valid", nil)
	}
	var req struct {
		OpticalPowerDBm     *float64 `json:"optical_power_dbm"`
		Latitude            *float64 `json:"latitude"`
		Longitude           *float64 `json:"longitude"`
		Notes               *string  `json:"notes"`
		NetworkArchitecture *string  `json:"network_architecture"`
	}
	if err := c.BodyParser(&req); err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Body request tidak valid", nil)
	}

	db := h.svc.repo.DB
	t, err := h.svc.repo.ByID(id)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusNotFound, false, "Tiket tidak ditemukan", nil)
	}
	if t.IsLocked {
		return helpers.ResponseUtils(c, http.StatusConflict, false, "Work order sudah diverifikasi dan dikunci; laporan lapangan tidak dapat diubah", nil)
	}

	arch := ""
	if req.NetworkArchitecture != nil && strings.TrimSpace(*req.NetworkArchitecture) != "" {
		arch = strings.ToUpper(strings.TrimSpace(*req.NetworkArchitecture))
		t.NetworkArchitecture = &arch
	} else if t.NetworkArchitecture != nil {
		arch = strings.ToUpper(strings.TrimSpace(*t.NetworkArchitecture))
	}

	if arch == "FTTH" && req.OpticalPowerDBm == nil && t.OpticalPowerDBm == nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Redaman optik (dBm) wajib diisi untuk jaringan FTTH", nil)
	}
	if req.OpticalPowerDBm != nil {
		if err := ValidateOpticalPower(*req.OpticalPowerDBm); err != nil {
			return helpers.ResponseUtils(c, http.StatusBadRequest, false, err.Error(), nil)
		}
		t.OpticalPowerDBm = req.OpticalPowerDBm
	}
	if (req.Latitude != nil) != (req.Longitude != nil) {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Koordinat GPS harus menyertakan latitude dan longitude", nil)
	}
	if req.Latitude != nil && req.Longitude != nil {
		if err := ValidateGPSCoords(*req.Latitude, *req.Longitude); err != nil {
			return helpers.ResponseUtils(c, http.StatusBadRequest, false, err.Error(), nil)
		}
		t.ReportLatitude = req.Latitude
		t.ReportLongitude = req.Longitude
	}
	if req.Notes != nil && strings.TrimSpace(*req.Notes) != "" {
		trimmed := strings.TrimSpace(*req.Notes)
		t.TechnicianNote = &trimmed
	}

	if err := db.Save(t).Error; err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, "Gagal menyimpan laporan lapangan", nil)
	}

	audit.RecordFromCtx(db, c, audit.ActionUpdate, audit.EntityWorkOrder, fmt.Sprintf("%d", id),
		nil,
		map[string]any{"optical_power_dbm": t.OpticalPowerDBm, "report_latitude": t.ReportLatitude, "report_longitude": t.ReportLongitude},
		map[string]any{"operation": "wo_field_report"})

	return helpers.ResponseUtils(c, http.StatusOK, true, "Laporan lapangan berhasil disimpan", t)
}

// SaveCustomerSignature handles POST /api/tickets/:id/signature (WO-07).
func (h *Handler) SaveCustomerSignature(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "ID tiket tidak valid", nil)
	}
	var req struct {
		SignatureDataURL string `json:"signature_data_url"`
		SignedBy         string `json:"signed_by"`
	}
	if err := c.BodyParser(&req); err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Body request tidak valid", nil)
	}
	req.SignedBy = strings.TrimSpace(req.SignedBy)
	if req.SignedBy == "" {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Nama penanda tangan (pelanggan) wajib diisi", nil)
	}

	rawPNG, err := DecodeSignatureDataURL(req.SignatureDataURL)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, err.Error(), nil)
	}

	db := h.svc.repo.DB
	t, err := h.svc.repo.ByID(id)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusNotFound, false, "Tiket tidak ditemukan", nil)
	}
	if t.IsLocked {
		return helpers.ResponseUtils(c, http.StatusConflict, false, "Work order sudah diverifikasi dan dikunci", nil)
	}

	sigDir := filepath.Join("public", "uploads", "signatures")
	if err := os.MkdirAll(sigDir, 0755); err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, "Gagal menyiapkan direktori tanda tangan", nil)
	}
	filename := fmt.Sprintf("wo_%d_%d.png", id, time.Now().Unix())
	fullPath := filepath.Join(sigDir, filename)
	if err := os.WriteFile(fullPath, rawPNG, 0644); err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, "Gagal menyimpan file tanda tangan", nil)
	}

	publicPath := "/uploads/signatures/" + filename
	now := time.Now()
	t.CustomerSignaturePath = &publicPath
	t.CustomerSignedBy = &req.SignedBy
	t.CustomerSignedAt = &now
	if err := db.Save(t).Error; err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, "Gagal memperbarui data tanda tangan tiket", nil)
	}

	audit.RecordFromCtx(db, c, audit.ActionUpdate, audit.EntityWorkOrder, fmt.Sprintf("%d", id),
		nil, map[string]any{"customer_signature_path": publicPath, "customer_signed_by": req.SignedBy},
		map[string]any{"operation": "wo_customer_signature"})

	return helpers.ResponseUtils(c, http.StatusOK, true, "Tanda tangan pelanggan berhasil disimpan", t)
}

// GetBeritaAcara handles GET /api/tickets/:id/berita-acara (WO-07).
func (h *Handler) GetBeritaAcara(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "ID tiket tidak valid", nil)
	}

	db := h.svc.repo.DB
	t, err := h.svc.repo.ByID(id)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusNotFound, false, "Tiket tidak ditemukan", nil)
	}

	var customer entities.Customer
	_ = db.First(&customer, "id = ?", t.CustomerID).Error
	var team []entities.TechnicianTeamMember
	_ = db.Where("ticket_id = ?", id).Find(&team).Error
	var statusLogs []entities.WorkOrderStatusLog
	_ = db.Where("ticket_id = ?", id).Order("created_at ASC").Find(&statusLogs).Error
	var materials []entities.WorkOrderMaterialUsage
	_ = db.Preload("Item").Where("ticket_id = ?", id).Find(&materials).Error
	var assetTx []entities.TicketAssetTransaction
	_ = db.Preload("AssetItem").Where("trouble_ticket_id = ?", id).Find(&assetTx).Error

	payload := fiber.Map{
		"ticket":             t,
		"customer":           customer,
		"team":               team,
		"status_logs":        statusLogs,
		"materials":          materials,
		"asset_transactions": assetTx,
	}

	if strings.EqualFold(c.Query("format"), "html") {
		signedBy := "-"
		if t.CustomerSignedBy != nil {
			signedBy = *t.CustomerSignedBy
		}
		sigImg := "<p><em>Belum ada tanda tangan</em></p>"
		if t.CustomerSignaturePath != nil && *t.CustomerSignaturePath != "" {
			sigImg = fmt.Sprintf(`<img src="%s" alt="Tanda Tangan" style="max-height:110px;border:1px solid #cbd5e1;"/>`, html.EscapeString(*t.CustomerSignaturePath))
		}
		optText := "-"
		if t.OpticalPowerDBm != nil {
			optText = fmt.Sprintf("%.2f dBm", *t.OpticalPowerDBm)
		}
		c.Set("Content-Type", "text/html; charset=utf-8")
		return c.SendString(fmt.Sprintf(`<!DOCTYPE html>
<html lang="id"><head><meta charset="utf-8"><title>Berita Acara WO #%d</title>
<style>body{font-family:Arial,sans-serif;margin:32px;color:#0f172a}table{width:100%%;border-collapse:collapse;margin-top:16px}td,th{border:1px solid #cbd5e1;padding:8px;text-align:left;font-size:13px}th{background:#f1f5f9}</style>
</head><body>
<h2>BERITA ACARA PENYELESAIAN WORK ORDER #%d</h2>
<table>
<tr><th>Pelanggan</th><td>%s (%s)</td></tr>
<tr><th>Judul Pekerjaan</th><td>%s</td></tr>
<tr><th>Klasifikasi / Stage</th><td>%s / %s</td></tr>
<tr><th>Redaman Optik</th><td>%s</td></tr>
<tr><th>Penanda Tangan</th><td>%s</td></tr>
</table>
<div style="margin-top:20px"><p>Tanda Tangan Pelanggan:</p>%s</div>
</body></html>`,
			t.ID, t.ID,
			html.EscapeString(customer.Name), html.EscapeString(customer.Address),
			html.EscapeString(t.Title),
			html.EscapeString(t.ClassificationID), html.EscapeString(NormalizeWOStage(t.WOStage)),
			html.EscapeString(optText),
			html.EscapeString(signedBy),
			sigImg,
		))
	}

	return helpers.ResponseUtils(c, http.StatusOK, true, "Data Berita Acara Work Order", payload)
}

// VerifyReject handles POST /api/tickets/:id/verify-reject (WO-09).
func (h *Handler) VerifyReject(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "ID tiket tidak valid", nil)
	}
	var req struct {
		Reason string `json:"reason"`
	}
	if err := c.BodyParser(&req); err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Body request tidak valid", nil)
	}
	req.Reason = strings.TrimSpace(req.Reason)
	if req.Reason == "" {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Alasan penolakan verifikasi wajib diisi", nil)
	}

	db := h.svc.repo.DB
	t, err := h.svc.repo.ByID(id)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusNotFound, false, "Tiket tidak ditemukan", nil)
	}

	prevStage := NormalizeWOStage(t.WOStage)
	actorID, _ := c.Locals("user_id").(string)
	done := false

	t.WOStage = "rejected"
	t.IsLocked = false
	t.VerifiedByCS = false
	t.TechnicianCompleted = &done
	t.Status = "ongoing"
	t.RejectionReason = &req.Reason
	if techRoleID, rErr := h.svc.repo.RoleIDByName(string(entities.AssignTech)); rErr == nil && techRoleID != "" {
		t.CurrentAssignee = techRoleID
	}

	if err := db.Save(t).Error; err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, "Gagal menolak laporan work order", nil)
	}

	_ = db.Create(&entities.WorkOrderStatusLog{
		TicketID:   id,
		FromStatus: prevStage,
		ToStatus:   "rejected",
		ChangedBy:  actorID,
		Reason:     req.Reason,
	}).Error

	if t.AssignedTo != nil && *t.AssignedTo != "" {
		var tech entities.User
		if err := db.Select("id", "name", "phone").First(&tech, "id = ?", *t.AssignedTo).Error; err == nil && strings.TrimSpace(tech.Phone) != "" {
			msg := fmt.Sprintf("[PERBAIKAN WO #%d] Laporan Anda dikembalikan koordinator (%s). Silakan perbaiki & submit ulang.", t.ID, req.Reason)
			dedup := fmt.Sprintf("wo-verify-reject:%d:%d", t.ID, time.Now().Unix()/60)
			_ = notifications.NewService(db).EnqueueRaw(tech.Phone, msg, "wo_verify_reject", dedup)
		}
	}

	go func(ticket *entities.TroubleTicket, reason string) {
		_ = h.svc.telegramService.SendTicketNotification("TECHNICIAN", ticket, "Laporan Ditolak Koordinator: "+reason)
	}(t, req.Reason)

	audit.RecordFromCtx(db, c, audit.ActionUpdate, audit.EntityWorkOrder, fmt.Sprintf("%d", id),
		map[string]any{"wo_stage": prevStage, "verified_by_cs": true},
		map[string]any{"wo_stage": "rejected", "is_locked": false, "rejection_reason": req.Reason},
		map[string]any{"operation": "wo_verify_reject"})

	return helpers.ResponseUtils(c, http.StatusOK, true, "Laporan work order ditolak dan dikembalikan ke teknisi", t)
}

// GetByID handles GET /api/tickets/:id returning ticket detail with customer geolocation & contact info.
func (h *Handler) GetByID(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "ID tiket tidak valid", nil)
	}
	var item TicketWithAssignee
	err = h.svc.repo.DB.Table("trouble_tickets t").
		Select("t.*, r1.name as assignee_name, r2.name as current_assignee_name, tt.name as type_name, c.name as customer_name, c.latitude as gps_lat, c.longitude as gps_lng, c.address as customer_address, c.phone as customer_phone").
		Joins("LEFT JOIN users r1 ON r1.id = t.assigned_to").
		Joins("LEFT JOIN roles r2 ON r2.id = t.current_assignee_role").
		Joins("LEFT JOIN trouble_type tt ON tt.id = t.type").
		Joins("LEFT JOIN customer c ON c.id = t.customer_id").
		Where("t.id = ?", id).
		Take(&item).Error
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusNotFound, false, "Tiket tidak ditemukan", nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Detail tiket berhasil dimuat", item)
}

func filterTicketsForScope(items []TicketWithAssignee, scope string) []TicketWithAssignee {
	scope = strings.ToLower(strings.TrimSpace(scope))
	if scope == "" || scope == "all" {
		return items
	}
	now := time.Now()
	startOfToday := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	endOfToday := startOfToday.Add(24 * time.Hour)
	weekStart := startOfToday.AddDate(0, 0, -int(startOfToday.Weekday()))
	weekEnd := weekStart.AddDate(0, 0, 7)

	filtered := make([]TicketWithAssignee, 0, len(items))
	for _, it := range items {
		ref := it.ScheduledAt
		if ref == nil {
			ref = it.CreatedAt
		}
		if ref == nil {
			continue
		}
		if scope == "today" {
			if !ref.Before(startOfToday) && ref.Before(endOfToday) {
				filtered = append(filtered, it)
			}
		} else if scope == "week" {
			if !ref.Before(weekStart) && ref.Before(weekEnd) {
				filtered = append(filtered, it)
			}
		} else {
			filtered = append(filtered, it)
		}
	}
	return filtered
}
