package ticketapi

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"skripsi-be/internal/audit"
	"skripsi-be/internal/helpers"
	"skripsi-be/internal/models/entities"
	"skripsi-be/internal/notifications"
	"skripsi-be/internal/telegram"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

// DefaultSLATargetHours returns fallback SLA resolution target hours for a classification & priority (WO-11).
func DefaultSLATargetHours(classificationID, priority string) int {
	cls := strings.ToLower(strings.TrimSpace(classificationID))
	prio := strings.ToLower(strings.TrimSpace(priority))
	if cls == "" {
		cls = "gangguan"
	}
	if prio == "" {
		prio = "normal"
	}

	switch cls {
	case "gangguan":
		switch prio {
		case "critical":
			return 4
		case "high":
			return 8
		case "low":
			return 48
		default:
			return 24
		}
	case "psb":
		switch prio {
		case "critical":
			return 12
		case "high":
			return 24
		default:
			return 48
		}
	case "dismantle":
		return 72
	case "lainnya":
		return 48
	default:
		return 24
	}
}

// ComputeSLADueAt calculates due timestamp using DB work_order_sla_configs with safe fallback.
func ComputeSLADueAt(db *gorm.DB, classificationID, priority string, createdAt time.Time) time.Time {
	targetHours := DefaultSLATargetHours(classificationID, priority)
	if db != nil {
		var cfg entities.WorkOrderSLAConfig
		cls := strings.ToLower(strings.TrimSpace(classificationID))
		prio := strings.ToLower(strings.TrimSpace(priority))
		if prio == "" {
			prio = "normal"
		}
		if err := db.Where("classification_id = ? AND priority = ? AND is_active = ?", cls, prio, true).
			First(&cfg).Error; err == nil && cfg.TargetHours > 0 {
			targetHours = cfg.TargetHours
		}
	}
	if createdAt.IsZero() {
		createdAt = time.Now()
	}
	return createdAt.Add(time.Duration(targetHours) * time.Hour)
}

// CheckAndEscalateOverdueWOs detects unescalated overdue work orders and notifies coordinator WA + Telegram (WO-11).
func CheckAndEscalateOverdueWOs(db *gorm.DB, now time.Time) (int, error) {
	if db == nil {
		return 0, nil
	}
	if now.IsZero() {
		now = time.Now()
	}

	var overdue []entities.TroubleTicket
	err := db.Where("status NOT IN ? AND wo_stage NOT IN ? AND sla_due_at IS NOT NULL AND sla_due_at <= ? AND sla_escalated_at IS NULL",
		[]string{"finished", "closed", "resolved"}, []string{"completed", "verified"}, now).
		Order("sla_due_at ASC").
		Limit(50).
		Find(&overdue).Error
	if err != nil {
		return 0, err
	}
	if len(overdue) == 0 {
		return 0, nil
	}

	coordPhone := strings.TrimSpace(os.Getenv("WO_SLA_ESCALATION_WA_PHONE"))
	if coordPhone == "" {
		coordPhone = strings.TrimSpace(os.Getenv("NOC_ALERT_WA_PHONE"))
	}

	escalated := 0
	for _, t := range overdue {
		if err := db.Model(&entities.TroubleTicket{}).Where("id = ?", t.ID).Update("sla_escalated_at", now).Error; err != nil {
			log.Printf("[wo-sla] failed to mark sla_escalated_at for ticket %d: %v", t.ID, err)
			continue
		}
		escalated++

		if coordPhone != "" {
			dueText := "-"
			if t.SLADueAt != nil {
				dueText = t.SLADueAt.Format("2006-01-02 15:04")
			}
			msg := fmt.Sprintf("[ESKALASI SLA WO #%d] %s (%s / prioritas %s) melewati batas SLA (%s). Mohon tindak lanjut koordinator.",
				t.ID, t.Title, t.ClassificationID, t.Priority, dueText)
			dedup := fmt.Sprintf("wo-sla-escalate:%d", t.ID)
			_ = notifications.NewService(db).EnqueueRaw(coordPhone, msg, "wo_sla_escalation", dedup)
		}
	}

	if escalated > 0 {
		go func(count int, first entities.TroubleTicket) {
			alert := fmt.Sprintf("⏰ [ESKALASI SLA WORK ORDER]\n%d Work Order melewati batas waktu SLA (contoh: #%d - %s).", count, first.ID, first.Title)
			if err := telegram.NewService().SendCustomNotification("CUSTOMER SERVICE", alert); err != nil {
				log.Printf("[wo-sla] telegram escalation failed: %v", err)
			}
		}(escalated, overdue[0])
	}

	return escalated, nil
}

// ListSLAConfigs handles GET /api/tickets/sla-configs (WO-11).
func (h *Handler) ListSLAConfigs(c *fiber.Ctx) error {
	var rows []entities.WorkOrderSLAConfig
	if err := h.svc.repo.DB.Order("classification_id ASC, target_hours ASC").Find(&rows).Error; err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, "Gagal memuat konfigurasi SLA", nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Konfigurasi SLA work order", rows)
}

// UpsertSLAConfig handles PUT /api/tickets/sla-configs (WO-11).
func (h *Handler) UpsertSLAConfig(c *fiber.Ctx) error {
	var req struct {
		ID                    string `json:"id"`
		ClassificationID      string `json:"classification_id"`
		Priority              string `json:"priority"`
		TargetHours           int    `json:"target_hours"`
		EscalateBeforeMinutes int    `json:"escalate_before_minutes"`
		IsActive              *bool  `json:"is_active"`
	}
	if err := c.BodyParser(&req); err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Body request tidak valid", nil)
	}
	req.ClassificationID = strings.ToLower(strings.TrimSpace(req.ClassificationID))
	req.Priority = strings.ToLower(strings.TrimSpace(req.Priority))
	if req.Priority == "" {
		req.Priority = "normal"
	}
	if req.ClassificationID == "" || req.TargetHours <= 0 {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "classification_id dan target_hours (> 0) wajib diisi", nil)
	}

	db := h.svc.repo.DB
	var cfg entities.WorkOrderSLAConfig
	if strings.TrimSpace(req.ID) != "" {
		_ = db.First(&cfg, "id = ?", strings.TrimSpace(req.ID)).Error
	}
	if cfg.ID == "" {
		_ = db.Where("classification_id = ? AND priority = ?", req.ClassificationID, req.Priority).First(&cfg).Error
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	if req.EscalateBeforeMinutes <= 0 {
		req.EscalateBeforeMinutes = 60
	}

	cfg.ClassificationID = req.ClassificationID
	cfg.Priority = req.Priority
	cfg.TargetHours = req.TargetHours
	cfg.EscalateBeforeMinutes = req.EscalateBeforeMinutes
	cfg.IsActive = isActive

	var saveErr error
	if cfg.ID == "" {
		cfg.ID = fmt.Sprintf("sla-%s-%s", req.ClassificationID, req.Priority)
		saveErr = db.Create(&cfg).Error
	} else {
		saveErr = db.Save(&cfg).Error
	}
	if saveErr != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, "Gagal menyimpan konfigurasi SLA", nil)
	}

	audit.RecordFromCtx(db, c, audit.ActionUpdate, audit.EntityWorkOrder, cfg.ID,
		nil, cfg, map[string]any{"operation": "wo_sla_config_upsert"})
	return helpers.ResponseUtils(c, http.StatusOK, true, "Konfigurasi SLA work order tersimpan", cfg)
}

// TriggerSLACheck handles POST /api/tickets/sla/check (WO-11).
func (h *Handler) TriggerSLACheck(c *fiber.Ctx) error {
	escalated, err := CheckAndEscalateOverdueWOs(h.svc.repo.DB, time.Now())
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, "Gagal memeriksa SLA work order", nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Pengecekan SLA work order selesai", fiber.Map{
		"escalated_count": escalated,
	})
}

