package mikrotik

import (
	"net/http"

	"skripsi-be/internal/audit"
	"skripsi-be/internal/config/database"
	"skripsi-be/internal/helpers"
	"skripsi-be/internal/isolation"
	"skripsi-be/internal/network"

	"github.com/gofiber/fiber/v2"
)

type runAutoIsolationRequest struct {
	DryRun          *bool `json:"dry_run"`
	GracePeriodDays *int  `json:"grace_period_days"`
}

// GetAutoIsolationConfig handles GET /api/admin/mikrotik/auto-isolation/config (PAY-05).
func (h *RouterOSHandler) GetAutoIsolationConfig(c *fiber.Ctx) error {
	return helpers.ResponseUtils(c, http.StatusOK, true, "Konfigurasi auto-isolir", isolation.LoadConfig())
}

// RunAutoIsolation handles POST /api/admin/mikrotik/auto-isolation/run (PAY-05).
func (h *RouterOSHandler) RunAutoIsolation(c *fiber.Ctx) error {
	var req runAutoIsolationRequest
	if len(c.Body()) > 0 {
		if err := c.BodyParser(&req); err != nil {
			return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Body request tidak valid", nil)
		}
	}

	dryRun := true
	if req.DryRun != nil {
		dryRun = *req.DryRun
	}

	db := database.GetDB()
	var ctrl network.RouterController
	if !dryRun {
		resolved, err := network.ResolveDefaultController(db)
		if err != nil {
			return helpers.ResponseUtils(c, http.StatusServiceUnavailable, false, err.Error(), nil)
		}
		ctrl = resolved
	}

	actorID, _ := c.Locals("user_id").(string)
	report, err := isolation.RunOverdueIsolation(c.Context(), db, ctrl, isolation.RunOptions{
		DryRun:          dryRun,
		GracePeriodDays: req.GracePeriodDays,
		ActorUserID:     actorID,
	})
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, err.Error(), nil)
	}

	if !dryRun {
		audit.RecordFromCtx(db, c, audit.ActionUpdate, audit.EntityServiceStatus, "auto-isolation", nil,
			map[string]any{
				"candidate_count": report.CandidateCount,
				"isolated_count":  report.IsolatedCount,
				"failed_count":    report.FailedCount,
			},
			map[string]any{"operation": "auto_isolation_run", "grace_period_days": report.GracePeriodDays})
	}

	msg := "Simulasi (dry-run) auto-isolir selesai"
	if !dryRun {
		msg = "Eksekusi auto-isolir selesai"
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, msg, report)
}
