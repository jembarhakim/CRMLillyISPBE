package invoice

import (
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"skripsi-be/internal/config/database"
	"skripsi-be/internal/helpers"
	"skripsi-be/internal/models/entities"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type LateFeeRunOptions struct {
	DryRun bool   `json:"dry_run"`
	AsOf   string `json:"as_of"`
	Force  bool   `json:"force"`
}

type LateFeeCandidateResult struct {
	InvoiceID    string  `json:"invoice_id"`
	CustomerID   string  `json:"customer_id"`
	CustomerName string  `json:"customer_name"`
	DueDate      string  `json:"due_date"`
	DaysLate     int     `json:"days_late"`
	BaseAmount   int64   `json:"base_amount"`
	FeeAmount    int64   `json:"fee_amount"`
	Action       string  `json:"action"` // applied, would_apply, skipped_exempt, skipped_already_charged
	Reason       string  `json:"reason,omitempty"`
}

type LateFeeRunReport struct {
	DryRun                bool                     `json:"dry_run"`
	AsOf                  string                   `json:"as_of"`
	Config                entities.LateFeeConfig   `json:"config"`
	EvaluatedCount        int                      `json:"evaluated_count"`
	AppliedCount          int                      `json:"applied_count"`
	SkippedExempt         int                      `json:"skipped_exempt"`
	SkippedAlreadyCharged int                      `json:"skipped_already_charged"`
	TotalFeeAmount        int64                    `json:"total_fee_amount"`
	Items                 []LateFeeCandidateResult `json:"items"`
}

func CalculateLateFeeAmount(cfg entities.LateFeeConfig, baseAmount int64, daysLate int) int64 {
	if daysLate <= 0 || baseAmount <= 0 || cfg.FeeValue <= 0 {
		return 0
	}
	var raw float64
	switch strings.ToLower(strings.TrimSpace(cfg.FeeType)) {
	case "percent":
		if cfg.PerDay {
			raw = float64(baseAmount) * (cfg.FeeValue / 100.0)
		} else {
			raw = float64(baseAmount) * (cfg.FeeValue / 100.0)
		}
	default: // fixed
		if cfg.PerDay {
			raw = cfg.FeeValue
		} else {
			raw = cfg.FeeValue
		}
	}
	if cfg.MaxFee > 0 && raw > cfg.MaxFee {
		raw = cfg.MaxFee
	}
	fee := int64(math.Round(raw))
	if fee < 0 {
		return 0
	}
	return fee
}

func GetOrCreateLateFeeConfig(db *gorm.DB) (entities.LateFeeConfig, error) {
	var cfg entities.LateFeeConfig
	if err := db.Order("updated_at DESC").First(&cfg).Error; err == nil {
		return cfg, nil
	}
	cfg = entities.LateFeeConfig{
		ID:        "default-late-fee",
		FeeType:   "fixed",
		FeeValue:  10000,
		GraceDays: 3,
		MaxFee:    50000,
		PerDay:    false,
		IsActive:  false,
	}
	_ = db.Create(&cfg).Error
	return cfg, nil
}

func ApplyLateFees(db *gorm.DB, asOf time.Time, dryRun bool, force bool) (*LateFeeRunReport, error) {
	cfg, err := GetOrCreateLateFeeConfig(db)
	if err != nil {
		return nil, err
	}
	asOfDate := time.Date(asOf.Year(), asOf.Month(), asOf.Day(), 0, 0, 0, 0, asOf.Location())
	asOfStr := asOfDate.Format("2006-01-02")

	rep := &LateFeeRunReport{
		DryRun: dryRun,
		AsOf:   asOfStr,
		Config: cfg,
		Items:  make([]LateFeeCandidateResult, 0),
	}

	if !cfg.IsActive && !force && !dryRun {
		return rep, nil
	}

	type overdueInv struct {
		ID            string
		CustomerID    *string
		CustomerName  string
		ExemptLateFee bool
		Amount        int64
		DueDate       time.Time
		Status        string
	}
	var invoices []overdueInv
	cutoff := asOfDate.AddDate(0, 0, -cfg.GraceDays)

	if err := db.Table("invoices i").
		Select("i.id, i.customer_id, COALESCE(c.name, '') AS customer_name, COALESCE(c.exempt_late_fee, 0) AS exempt_late_fee, i.amount, i.due_date, i.status").
		Joins("LEFT JOIN customer c ON c.id = i.customer_id").
		Where("i.status IN ? AND i.due_date < ? AND i.customer_id IS NOT NULL AND i.customer_id <> ''",
			[]string{"unpaid", "pending", "partial"}, cutoff).
		Order("i.due_date ASC").
		Scan(&invoices).Error; err != nil {
		return nil, err
	}

	for _, inv := range invoices {
		rep.EvaluatedCount++
		custID := ""
		if inv.CustomerID != nil {
			custID = *inv.CustomerID
		}
		dueDay := time.Date(inv.DueDate.Year(), inv.DueDate.Month(), inv.DueDate.Day(), 0, 0, 0, 0, asOfDate.Location())
		daysLate := int(asOfDate.Sub(dueDay).Hours()/24) - cfg.GraceDays
		if daysLate <= 0 {
			continue
		}

		resItem := LateFeeCandidateResult{
			InvoiceID:    inv.ID,
			CustomerID:   custID,
			CustomerName: inv.CustomerName,
			DueDate:      dueDay.Format("2006-01-02"),
			DaysLate:     daysLate,
			BaseAmount:   inv.Amount,
		}

		if inv.ExemptLateFee {
			rep.SkippedExempt++
			resItem.Action = "skipped_exempt"
			resItem.Reason = "Pelanggan dikecualikan dari denda"
			rep.Items = append(rep.Items, resItem)
			continue
		}

		var existingCount int64
		var cumFee float64
		if cfg.PerDay {
			_ = db.Model(&entities.InvoiceLateFeeLog{}).
				Where("invoice_id = ? AND fee_date = ?", inv.ID, asOfStr).
				Count(&existingCount).Error
			_ = db.Model(&entities.InvoiceLateFeeLog{}).
				Select("COALESCE(SUM(fee_amount), 0)").
				Where("invoice_id = ?", inv.ID).
				Scan(&cumFee).Error
		} else {
			_ = db.Model(&entities.InvoiceLateFeeLog{}).
				Where("invoice_id = ?", inv.ID).
				Count(&existingCount).Error
		}
		if existingCount > 0 {
			rep.SkippedAlreadyCharged++
			resItem.Action = "skipped_already_charged"
			resItem.Reason = "Denda sudah diterapkan sebelumnya"
			rep.Items = append(rep.Items, resItem)
			continue
		}

		fee := CalculateLateFeeAmount(cfg, inv.Amount, daysLate)
		if cfg.PerDay && cfg.MaxFee > 0 && cumFee+float64(fee) > cfg.MaxFee {
			rem := int64(math.Round(cfg.MaxFee - cumFee))
			if rem < 0 {
				rem = 0
			}
			fee = rem
		}
		if fee <= 0 {
			continue
		}
		resItem.FeeAmount = fee

		if dryRun {
			resItem.Action = "would_apply"
			rep.AppliedCount++
			rep.TotalFeeAmount += fee
			rep.Items = append(rep.Items, resItem)
			continue
		}

		err := db.Transaction(func(tx *gorm.DB) error {
			itemID := uuid.New().String()
			now := time.Now()
			itemName := fmt.Sprintf("Denda Keterlambatan (%s, +%d hari)", asOfStr, daysLate)
			if err := tx.Create(&entities.InvoiceItems{
				ID:        itemID,
				Name:      itemName,
				Qty:       1,
				Price:     fee,
				Total:     fee,
				InvoiceID: inv.ID,
				CreatedAt: now,
				UpdatedAt: now,
			}).Error; err != nil {
				return err
			}
			if err := tx.Model(&entities.Invoice{}).
				Where("id = ?", inv.ID).
				Updates(map[string]any{
					"amount":    gorm.Expr("amount + ?", fee),
					"updatedAt": now,
				}).Error; err != nil {
				return err
			}
			logRow := entities.InvoiceLateFeeLog{
				ID:            uuid.New().String(),
				InvoiceID:     inv.ID,
				CustomerID:    custID,
				FeeDate:       asOfStr,
				DaysLate:      daysLate,
				FeeAmount:     float64(fee),
				InvoiceItemID: &itemID,
			}
			return tx.Create(&logRow).Error
		})
		if err != nil {
			resItem.Action = "error"
			resItem.Reason = err.Error()
		} else {
			resItem.Action = "applied"
			rep.AppliedCount++
			rep.TotalFeeAmount += fee
		}
		rep.Items = append(rep.Items, resItem)
	}

	return rep, nil
}

func (h AdminInvoiceHandlerStruct) GetLateFeeConfigHandler(c *fiber.Ctx) error {
	cfg, err := GetOrCreateLateFeeConfig(database.GetDB())
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Konfigurasi denda keterlambatan dimuat", cfg)
}

func (h AdminInvoiceHandlerStruct) UpdateLateFeeConfigHandler(c *fiber.Ctx) error {
	var req entities.LateFeeConfig
	if err := c.BodyParser(&req); err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Body request tidak valid", nil)
	}
	db := database.GetDB()
	cfg, err := GetOrCreateLateFeeConfig(db)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, err.Error(), nil)
	}
	ft := strings.ToLower(strings.TrimSpace(req.FeeType))
	if ft != "fixed" && ft != "percent" {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "fee_type harus fixed atau percent", nil)
	}
	if req.FeeValue < 0 || req.GraceDays < 0 || req.MaxFee < 0 {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Nilai denda dan grace_days tidak boleh negatif", nil)
	}
	actorID, _ := c.Locals("user_id").(string)
	cfg.FeeType = ft
	cfg.FeeValue = req.FeeValue
	cfg.GraceDays = req.GraceDays
	cfg.MaxFee = req.MaxFee
	cfg.PerDay = req.PerDay
	cfg.IsActive = req.IsActive
	if actorID != "" {
		cfg.UpdatedBy = &actorID
	}
	cfg.UpdatedAt = time.Now()
	if err := db.Save(&cfg).Error; err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Konfigurasi denda keterlambatan diperbarui", cfg)
}

func (h AdminInvoiceHandlerStruct) RunLateFeeHandler(c *fiber.Ctx) error {
	var req LateFeeRunOptions
	_ = c.BodyParser(&req)
	asOf := time.Now()
	if strings.TrimSpace(req.AsOf) != "" {
		if parsed, err := time.Parse("2006-01-02", strings.TrimSpace(req.AsOf)); err == nil {
			asOf = parsed
		}
	}
	rep, err := ApplyLateFees(database.GetDB(), asOf, req.DryRun, req.Force)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Perhitungan denda keterlambatan selesai", rep)
}
