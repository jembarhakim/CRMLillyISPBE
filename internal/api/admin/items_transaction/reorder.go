package items_transaction

import (
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"skripsi-be/internal/config/database"
	"skripsi-be/internal/helpers"
	"skripsi-be/internal/models/entities"
	"skripsi-be/internal/notifications"
	"skripsi-be/internal/telegram"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type ReorderItemDTO struct {
	ItemID            string  `json:"item_id"`
	Name              string  `json:"name"`
	DefaultUnit       string  `json:"default_unit"`
	Category          *string `json:"category,omitempty"`
	CurrentStock      int     `json:"current_stock"`
	MinimumStock      int     `json:"minimum_stock"`
	ShortageQty       int     `json:"shortage_qty"`
	SuggestedOrderQty int     `json:"suggested_order_qty"`
	Severity          string  `json:"severity"` // out_of_stock, critical, low
}

type ReorderSummary struct {
	TotalItemsTracked int              `json:"total_items_tracked"`
	NeedReorderCount  int              `json:"need_reorder_count"`
	OutOfStockCount   int              `json:"out_of_stock_count"`
	CriticalCount     int              `json:"critical_count"`
	Items             []ReorderItemDTO `json:"items"`
}

// ComputeReorderList compares each item's current stock against items.minimum_stock (INV-04).
func ComputeReorderList(db *gorm.DB, includeHealthy bool) (*ReorderSummary, error) {
	type rawRow struct {
		ID           string
		Name         string
		DefaultUnit  string
		Category     *string
		MinimumStock int
		CurrentStock int
	}
	var rows []rawRow
	sql := `
		SELECT i.id, i.name, i.default_unit, i.category, i.minimum_stock,
		       COALESCE(SUM(m.qty), 0) AS current_stock
		FROM items i
		LEFT JOIN (` + stockBalanceUnionSQL + `) m ON m.item_id = i.id
		GROUP BY i.id, i.name, i.default_unit, i.category, i.minimum_stock
		ORDER BY (COALESCE(SUM(m.qty), 0) - i.minimum_stock) ASC, i.name ASC
	`
	if err := db.Raw(sql).Scan(&rows).Error; err != nil {
		return nil, err
	}

	summary := &ReorderSummary{
		TotalItemsTracked: len(rows),
		Items:             make([]ReorderItemDTO, 0),
	}

	for _, r := range rows {
		if r.MinimumStock <= 0 {
			continue
		}
		isLow := r.CurrentStock <= r.MinimumStock
		if !isLow && !includeHealthy {
			continue
		}
		shortage := r.MinimumStock - r.CurrentStock
		if shortage < 0 {
			shortage = 0
		}
		suggested := r.MinimumStock*2 - r.CurrentStock
		if suggested < r.MinimumStock {
			suggested = r.MinimumStock
		}
		if suggested < 0 {
			suggested = 0
		}
		severity := "ok"
		if isLow {
			summary.NeedReorderCount++
			if r.CurrentStock <= 0 {
				severity = "out_of_stock"
				summary.OutOfStockCount++
			} else if float64(r.CurrentStock) < float64(r.MinimumStock)*0.5 {
				severity = "critical"
				summary.CriticalCount++
			} else {
				severity = "low"
			}
		}
		summary.Items = append(summary.Items, ReorderItemDTO{
			ItemID:            r.ID,
			Name:              r.Name,
			DefaultUnit:       r.DefaultUnit,
			Category:          r.Category,
			CurrentStock:      r.CurrentStock,
			MinimumStock:      r.MinimumStock,
			ShortageQty:       shortage,
			SuggestedOrderQty: suggested,
			Severity:          severity,
		})
	}

	sort.Slice(summary.Items, func(i, j int) bool {
		return summary.Items[i].CurrentStock-summary.Items[i].MinimumStock < summary.Items[j].CurrentStock-summary.Items[j].MinimumStock
	})
	return summary, nil
}

// CheckAndAlertLowStock sends daily anti-spam notifications for items at or below minimum_stock (INV-04).
func CheckAndAlertLowStock(db *gorm.DB, now time.Time) (int, error) {
	summary, err := ComputeReorderList(db, false)
	if err != nil {
		return 0, err
	}
	if len(summary.Items) == 0 {
		return 0, nil
	}
	alertDate := now.Format("2006-01-02")
	var newlyAlerted []ReorderItemDTO

	for _, item := range summary.Items {
		var exists int64
		if err := db.Model(&entities.LowStockAlertLog{}).
			Where("item_id = ? AND alert_date = ?", item.ItemID, alertDate).
			Count(&exists).Error; err == nil && exists > 0 {
			continue
		}
		logRow := entities.LowStockAlertLog{
			ID:           uuid.New().String(),
			ItemID:       item.ItemID,
			AlertDate:    alertDate,
			CurrentStock: item.CurrentStock,
			MinimumStock: item.MinimumStock,
			SentAt:       now,
		}
		if err := db.Create(&logRow).Error; err == nil {
			newlyAlerted = append(newlyAlerted, item)
		}
	}

	if len(newlyAlerted) == 0 {
		return 0, nil
	}

	if !strings.EqualFold(strings.TrimSpace(os.Getenv("NOC_ALERT_ENABLED")), "false") {
		lines := make([]string, 0, len(newlyAlerted))
		for i, it := range newlyAlerted {
			if i >= 10 {
				lines = append(lines, fmt.Sprintf("...dan %d item lainnya", len(newlyAlerted)-10))
				break
			}
			lines = append(lines, fmt.Sprintf("- %s: stok %d %s (min %d, saran beli %d)", it.Name, it.CurrentStock, it.DefaultUnit, it.MinimumStock, it.SuggestedOrderQty))
		}
		msg := fmt.Sprintf("📦 [PERINGATAN STOK MINIMUM]\n%d barang perlu segera dipesan:\n%s", len(newlyAlerted), strings.Join(lines, "\n"))
		_ = telegram.NewService().SendCustomNotification("LOGISTICS", msg)
		if logisticsPhone := strings.TrimSpace(os.Getenv("LOGISTICS_ALERT_WA_PHONE")); logisticsPhone != "" {
			_ = notifications.NewService(db).EnqueueRaw(logisticsPhone, msg, "low_stock_alert", "low-stock:"+alertDate)
		}
	}

	return len(newlyAlerted), nil
}

func (h *ItemsTransactionHandlerStruct) GetReorderListHandler(c *fiber.Ctx) error {
	includeAll := strings.EqualFold(c.Query("include_healthy"), "true")
	summary, err := ComputeReorderList(database.GetDB(), includeAll)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Daftar pengadaan stok minimum berhasil dimuat", summary)
}

func (h *ItemsTransactionHandlerStruct) CheckLowStockAlertsHandler(c *fiber.Ctx) error {
	count, err := CheckAndAlertLowStock(database.GetDB(), time.Now())
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, err.Error(), nil)
	}
	summary, _ := ComputeReorderList(database.GetDB(), false)
	return helpers.ResponseUtils(c, http.StatusOK, true, "Pengecekan alert stok minimum selesai", fiber.Map{
		"alerted_count": count,
		"reorder_items": summary,
	})
}
