package dashboard

import (
	"net/http"
	"time"

	"skripsi-be/internal/config/database"
	"skripsi-be/internal/helpers"
	"skripsi-be/internal/models/entities"

	"github.com/gofiber/fiber/v2"
)

type WarRoomTodayWO struct {
	Total      int64 `json:"total"`
	Completed  int64 `json:"completed"`
	Pending    int64 `json:"pending"`
	InProgress int64 `json:"in_progress"`
	OverdueSLA int64 `json:"overdue_sla"`
}

type WarRoomDeviceItem struct {
	ID          string     `json:"id"`
	DeviceName  string     `json:"device_name"`
	DisplayName string     `json:"display_name"`
	IPAddress   string     `json:"ip_address"`
	Status      string     `json:"status"`
	MapName     string     `json:"map_name"`
	LastDownAt  *time.Time `json:"last_down_at"`
}

type WarRoomNetworkHealth struct {
	TotalDevices  int64               `json:"total_devices"`
	Up            int64               `json:"up"`
	Down          int64               `json:"down"`
	PartiallyDown int64               `json:"partially_down"`
	DownDevices   []WarRoomDeviceItem `json:"down_devices"`
}

type WarRoomMassIncidents struct {
	ActiveCount       int64                   `json:"active_count"`
	AffectedCustomers int64                   `json:"affected_customers"`
	Items             []entities.MassIncident `json:"items"`
}

type WarRoomOpticalHealth struct {
	CriticalCount int64 `json:"critical_count"`
	WarningCount  int64 `json:"warning_count"`
	NormalCount   int64 `json:"normal_count"`
}

type WarRoomTrendPoint struct {
	Date     string `json:"date"`
	Created  int64  `json:"created"`
	Resolved int64  `json:"resolved"`
}

type WarRoomPSBAchievement struct {
	Month           string `json:"month"`
	CompletedPSB    int64  `json:"completed_psb"`
	PendingPSB      int64  `json:"pending_psb"`
	ActiveCustomers int64  `json:"active_customers"`
	TargetPSB       int64  `json:"target_psb"`
}

// GetWarRoom returns live operational War Room telemetry (DSH-01).
func (h *AdminDashboardHandlerStruct) GetWarRoom(c *fiber.Ctx) error {
	db := database.GetDB()
	now := time.Now()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	tomorrowStart := todayStart.Add(24 * time.Hour)

	var wo WarRoomTodayWO
	_ = db.Model(&entities.TroubleTicket{}).
		Where("created_at >= ? AND created_at < ? OR (scheduled_at >= ? AND scheduled_at < ?)", todayStart, tomorrowStart, todayStart, tomorrowStart).
		Count(&wo.Total).Error
	_ = db.Model(&entities.TroubleTicket{}).
		Where("(created_at >= ? AND created_at < ? OR (scheduled_at >= ? AND scheduled_at < ?)) AND (status = 'finished' OR wo_stage IN ('completed','verified'))", todayStart, tomorrowStart, todayStart, tomorrowStart).
		Count(&wo.Completed).Error
	_ = db.Model(&entities.TroubleTicket{}).
		Where("(created_at >= ? AND created_at < ? OR (scheduled_at >= ? AND scheduled_at < ?)) AND status IN ('ongoing') AND wo_stage IN ('assigned','on_the_way','in_progress')", todayStart, tomorrowStart, todayStart, tomorrowStart).
		Count(&wo.InProgress).Error
	_ = db.Model(&entities.TroubleTicket{}).
		Where("status <> 'finished' AND wo_stage NOT IN ('completed','verified','cancelled') AND sla_due_at IS NOT NULL AND sla_due_at < ?", now).
		Count(&wo.OverdueSLA).Error
	wo.Pending = wo.Total - wo.Completed
	if wo.Pending < 0 {
		wo.Pending = 0
	}

	var net WarRoomNetworkHealth
	_ = db.Model(&entities.DudeDeviceStatus{}).Count(&net.TotalDevices).Error
	_ = db.Model(&entities.DudeDeviceStatus{}).Where("LOWER(status) IN ?", []string{"up", "online"}).Count(&net.Up).Error
	_ = db.Model(&entities.DudeDeviceStatus{}).Where("LOWER(status) IN ?", []string{"down", "offline"}).Count(&net.Down).Error
	_ = db.Model(&entities.DudeDeviceStatus{}).Where("LOWER(status) = ?", "partially down").Count(&net.PartiallyDown).Error
	_ = db.Model(&entities.DudeDeviceStatus{}).
		Select("id, name AS device_name, display_name, ip_address, status, map_name, last_down_at").
		Where("LOWER(status) IN ?", []string{"down", "offline", "partially down"}).
		Order("COALESCE(last_down_at, last_seen, updated_at) DESC").
		Limit(20).
		Scan(&net.DownDevices).Error

	var mi WarRoomMassIncidents
	_ = db.Model(&entities.MassIncident{}).
		Where("status IN ?", []string{"active", "investigating"}).
		Order("detected_at DESC").Find(&mi.Items).Error
	mi.ActiveCount = int64(len(mi.Items))
	for _, it := range mi.Items {
		mi.AffectedCustomers += int64(it.AffectedCount)
	}

	var opt WarRoomOpticalHealth
	optSQL := `
		SELECT latest.status, COUNT(*) AS cnt
		FROM onu_readings latest
		INNER JOIN (
			SELECT customer_id, MAX(recorded_at) AS max_rec FROM onu_readings GROUP BY customer_id
		) grp ON grp.customer_id = latest.customer_id AND grp.max_rec = latest.recorded_at
		GROUP BY latest.status
	`
	type statusCnt struct {
		Status string
		Cnt    int64
	}
	var optRows []statusCnt
	if err := db.Raw(optSQL).Scan(&optRows).Error; err == nil {
		for _, r := range optRows {
			switch r.Status {
			case "critical":
				opt.CriticalCount = r.Cnt
			case "warning":
				opt.WarningCount = r.Cnt
			default:
				opt.NormalCount = r.Cnt
			}
		}
	}

	// 14-day trouble trend
	trendStart := todayStart.AddDate(0, 0, -13)
	type dayCnt struct {
		D string
		C int64
	}
	var createdRows, resolvedRows []dayCnt
	_ = db.Raw("SELECT DATE_FORMAT(created_at, '%Y-%m-%d') AS d, COUNT(*) AS c FROM trouble_tickets WHERE created_at >= ? GROUP BY d", trendStart).Scan(&createdRows).Error
	_ = db.Raw("SELECT DATE_FORMAT(updated_at, '%Y-%m-%d') AS d, COUNT(*) AS c FROM trouble_tickets WHERE updated_at >= ? AND status = 'finished' GROUP BY d", trendStart).Scan(&resolvedRows).Error
	cMap := map[string]int64{}
	rMap := map[string]int64{}
	for _, r := range createdRows {
		cMap[r.D] = r.C
	}
	for _, r := range resolvedRows {
		rMap[r.D] = r.C
	}
	trend := make([]WarRoomTrendPoint, 0, 14)
	for i := 0; i < 14; i++ {
		dStr := trendStart.AddDate(0, 0, i).Format("2006-01-02")
		trend = append(trend, WarRoomTrendPoint{
			Date:     dStr,
			Created:  cMap[dStr],
			Resolved: rMap[dStr],
		})
	}

	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	var psb WarRoomPSBAchievement
	psb.Month = monthStart.Format("2006-01")
	psb.TargetPSB = 30
	_ = db.Table("customer_installations").Where("created_at >= ? AND status IN ?", monthStart, []string{"verified", "completed", "active", "installed"}).Count(&psb.CompletedPSB).Error
	_ = db.Table("customer_installations").Where("created_at >= ? AND status NOT IN ?", monthStart, []string{"verified", "completed", "active", "installed", "cancelled", "rejected"}).Count(&psb.PendingPSB).Error
	_ = db.Table("customer").Where("deleted_at IS NULL AND is_internet = 'yes'").Count(&psb.ActiveCustomers).Error

	// Low stock count quick summary (INV-04)
	var lowStockCount int64
	_ = db.Raw(`
		SELECT COUNT(*) FROM (
			SELECT i.id, i.minimum_stock, COALESCE(SUM(m.qty), 0) AS bal
			FROM items i
			LEFT JOIN (
				SELECT d.item_id, COALESCE(d.QtyMasuk, 0) AS qty FROM detail_itemsmasuk d
				UNION ALL
				SELECT d.item_id, -COALESCE(d.QtyKeluar, 0) AS qty FROM detail_itemskeluar d
			) m ON m.item_id = i.id
			WHERE i.minimum_stock > 0
			GROUP BY i.id, i.minimum_stock
			HAVING bal <= i.minimum_stock
		) low_tbl
	`).Scan(&lowStockCount).Error

	return helpers.ResponseUtils(c, http.StatusOK, true, "Data War Room operasional dimuat", fiber.Map{
		"wo_today":             wo,
		"network_health":       net,
		"mass_incidents":       mi,
		"optical_health":       opt,
		"daily_trouble_trend":  trend,
		"psb_achievement":      psb,
		"low_stock_count":      lowStockCount,
		"generated_at":         now.Format(time.RFC3339),
	})
}
