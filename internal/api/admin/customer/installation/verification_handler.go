package customerinstallation

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"skripsi-be/internal/audit"
	"skripsi-be/internal/config/database"
	"skripsi-be/internal/helpers"
	"skripsi-be/internal/models/entities"
	"skripsi-be/internal/notifications"
	"skripsi-be/internal/telegram"

	"github.com/gofiber/fiber/v2"
)

// VerifyInstallationReport handles POST /api/admin/customer-installation/:id/verify (WO-09).
func (c AdminInstallationReportControllerStruct) VerifyInstallationReport(ctx *fiber.Ctx) error {
	id := strings.TrimSpace(ctx.Params("id"))
	if id == "" {
		return helpers.ResponseUtils(ctx, http.StatusBadRequest, false, "ID instalasi wajib diisi", nil)
	}

	db := database.GetDB()
	var inst entities.CustomerInstallation
	if err := db.Where("deleted_at IS NULL").First(&inst, "id = ?", id).Error; err != nil {
		return helpers.ResponseUtils(ctx, http.StatusNotFound, false, "Laporan instalasi tidak ditemukan", nil)
	}

	actorID, _ := ctx.Locals("user_id").(string)
	now := time.Now()
	prevStatus := inst.VerificationStatus

	if err := db.Model(&entities.CustomerInstallation{}).Where("id = ?", id).Updates(map[string]any{
		"verification_status": "verified",
		"verified_by":         actorID,
		"verified_at":         now,
		"rejection_reason":    nil,
	}).Error; err != nil {
		return helpers.ResponseUtils(ctx, http.StatusInternalServerError, false, "Gagal memverifikasi laporan instalasi", nil)
	}

	audit.RecordFromCtx(db, ctx, audit.ActionUpdate, audit.EntityWorkOrder, id,
		map[string]any{"verification_status": prevStatus},
		map[string]any{"verification_status": "verified", "verified_by": actorID, "verified_at": now},
		map[string]any{"operation": "psb_installation_verify"})

	_ = db.First(&inst, "id = ?", id).Error
	return helpers.ResponseUtils(ctx, http.StatusOK, true, "Laporan instalasi berhasil diverifikasi koordinator", inst)
}

// RejectInstallationReport handles POST /api/admin/customer-installation/:id/reject (WO-09).
func (c AdminInstallationReportControllerStruct) RejectInstallationReport(ctx *fiber.Ctx) error {
	id := strings.TrimSpace(ctx.Params("id"))
	if id == "" {
		return helpers.ResponseUtils(ctx, http.StatusBadRequest, false, "ID instalasi wajib diisi", nil)
	}

	var req struct {
		Reason string `json:"reason"`
	}
	if err := ctx.BodyParser(&req); err != nil {
		return helpers.ResponseUtils(ctx, http.StatusBadRequest, false, "Body request tidak valid", nil)
	}
	req.Reason = strings.TrimSpace(req.Reason)
	if req.Reason == "" {
		return helpers.ResponseUtils(ctx, http.StatusBadRequest, false, "Alasan penolakan laporan PSB wajib diisi", nil)
	}

	db := database.GetDB()
	var inst entities.CustomerInstallation
	if err := db.Where("deleted_at IS NULL").First(&inst, "id = ?", id).Error; err != nil {
		return helpers.ResponseUtils(ctx, http.StatusNotFound, false, "Laporan instalasi tidak ditemukan", nil)
	}

	actorID, _ := ctx.Locals("user_id").(string)
	prevStatus := inst.VerificationStatus

	if err := db.Model(&entities.CustomerInstallation{}).Where("id = ?", id).Updates(map[string]any{
		"verification_status": "rejected",
		"rejection_reason":    req.Reason,
		"verified_by":         actorID,
		"verified_at":         nil,
	}).Error; err != nil {
		return helpers.ResponseUtils(ctx, http.StatusInternalServerError, false, "Gagal menolak laporan instalasi", nil)
	}

	if inst.TechnicianID != nil && strings.TrimSpace(*inst.TechnicianID) != "" {
		var tech entities.User
		if err := db.Select("id", "name", "phone").First(&tech, "id = ?", *inst.TechnicianID).Error; err == nil && strings.TrimSpace(tech.Phone) != "" {
			msg := fmt.Sprintf("[PERBAIKAN PSB] Laporan instalasi ID %s ditolak koordinator: %s", inst.ID, req.Reason)
			dedup := fmt.Sprintf("psb-reject:%s:%d", inst.ID, time.Now().Unix()/60)
			_ = notifications.NewService(db).EnqueueRaw(tech.Phone, msg, "psb_verify_reject", dedup)
		}
	}

	go func(instID, reason string) {
		_ = telegram.NewService().SendCustomNotification("TECHNICIAN", fmt.Sprintf("❌ Laporan PSB %s ditolak koordinator: %s", instID, reason))
	}(inst.ID, req.Reason)

	audit.RecordFromCtx(db, ctx, audit.ActionUpdate, audit.EntityWorkOrder, id,
		map[string]any{"verification_status": prevStatus},
		map[string]any{"verification_status": "rejected", "rejection_reason": req.Reason},
		map[string]any{"operation": "psb_installation_reject"})

	_ = db.First(&inst, "id = ?", id).Error
	return helpers.ResponseUtils(ctx, http.StatusOK, true, "Laporan instalasi ditolak dan dikembalikan ke teknisi", inst)
}

