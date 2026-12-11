package ticketapi

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"skripsi-be/internal/helpers"

	"github.com/gofiber/fiber/v2"
)

// TechnicianProductivityRow summarizes unified PSB + trouble ticket metrics per technician (WO-08).
type TechnicianProductivityRow struct {
	TechnicianID     string  `json:"technician_id"`
	TechnicianName   string  `json:"technician_name"`
	TechnicianPhone  string  `json:"technician_phone,omitempty"`
	TotalWO          int     `json:"total_wo"`
	PSBCount         int     `json:"psb_count"`
	TroubleCount     int     `json:"trouble_count"`
	DismantleCount   int     `json:"dismantle_count"`
	CompletedCount   int     `json:"completed_count"`
	AvgDurationHours float64 `json:"avg_duration_hours"`
	SLAMetCount      int     `json:"sla_met_count"`
	SLABreachedCount int     `json:"sla_breached_count"`
	SLACompliancePct float64 `json:"sla_compliance_pct"`
}

// TechnicianProductivityReport handles GET /api/tickets/reports/productivity (WO-08).
func (h *Handler) TechnicianProductivityReport(c *fiber.Ctx) error {
	startStr := strings.TrimSpace(c.Query("start_date"))
	endStr := strings.TrimSpace(c.Query("end_date"))
	filterTechID := strings.TrimSpace(c.Query("technician_id"))
	areaID := strings.TrimSpace(c.Query("area_id"))
	format := strings.ToLower(strings.TrimSpace(c.Query("format", "json")))

	var startAt, endAt *time.Time
	if startStr != "" {
		if t, err := parseFlexibleDateTime(startStr); err == nil && t != nil {
			dayStart := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
			startAt = &dayStart
		}
	}
	if endStr != "" {
		if t, err := parseFlexibleDateTime(endStr); err == nil && t != nil {
			dayEnd := time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 999999999, time.Local)
			endAt = &dayEnd
		}
	}

	db := h.svc.repo.DB

	type techUser struct {
		ID    string `gorm:"column:id"`
		Name  string `gorm:"column:name"`
		Phone string `gorm:"column:phone"`
	}
	var techUsers []techUser
	uq := db.Table("users u").
		Select("u.id, u.name, u.phone").
		Joins("JOIN roles r ON r.id = u.role_id").
		Where("UPPER(r.name) = ?", "TECHNICIAN")
	if filterTechID != "" {
		uq = uq.Where("u.id = ?", filterTechID)
	}
	_ = uq.Order("u.name ASC").Scan(&techUsers).Error

	type techAccumulator struct {
		row           TechnicianProductivityRow
		totalDuration float64
		durationCount int
	}
	accMap := make(map[string]*techAccumulator)
	for _, u := range techUsers {
		accMap[u.ID] = &techAccumulator{
			row: TechnicianProductivityRow{
				TechnicianID:    u.ID,
				TechnicianName:  u.Name,
				TechnicianPhone: u.Phone,
			},
		}
	}
	ensureAcc := func(techID string) *techAccumulator {
		if a, ok := accMap[techID]; ok {
			return a
		}
		if filterTechID != "" && filterTechID != techID {
			return nil
		}
		a := &techAccumulator{
			row: TechnicianProductivityRow{
				TechnicianID:   techID,
				TechnicianName: techID,
			},
		}
		accMap[techID] = a
		return a
	}

	// 1. Aggregate trouble_tickets (gangguan, psb tickets, dismantle, lainnya)
	type ticketMetricRow struct {
		ID               uint64     `gorm:"column:id"`
		ClassificationID string     `gorm:"column:classification_id"`
		Status           string     `gorm:"column:status"`
		WOStage          string     `gorm:"column:wo_stage"`
		AssignedTo       *string    `gorm:"column:assigned_to"`
		SLADueAt         *time.Time `gorm:"column:sla_due_at"`
		VerifiedAt       *time.Time `gorm:"column:verified_at"`
		CreatedAt        *time.Time `gorm:"column:created_at"`
		UpdatedAt        *time.Time `gorm:"column:updated_at"`
		CustomerAreaID   string     `gorm:"column:area_id"`
	}
	var ticketRows []ticketMetricRow
	tq := db.Table("trouble_tickets t").
		Select("t.id, t.classification_id, t.status, t.wo_stage, t.assigned_to, t.sla_due_at, t.verified_at, t.created_at, t.updated_at, COALESCE(c.area_id, '') as area_id").
		Joins("LEFT JOIN customer c ON c.id COLLATE utf8mb4_unicode_ci = t.customer_id COLLATE utf8mb4_unicode_ci")
	if startAt != nil {
		tq = tq.Where("t.created_at >= ?", *startAt)
	}
	if endAt != nil {
		tq = tq.Where("t.created_at <= ?", *endAt)
	}
	if areaID != "" {
		tq = tq.Where("c.area_id = ?", areaID)
	}
	_ = tq.Scan(&ticketRows).Error

	type teamLink struct {
		TicketID uint64 `gorm:"column:ticket_id"`
		UserID   string `gorm:"column:user_id"`
	}
	var teamLinks []teamLink
	_ = db.Table("technician_team_members").Select("ticket_id, user_id").Scan(&teamLinks).Error
	teamByTicket := make(map[uint64][]string)
	for _, tl := range teamLinks {
		teamByTicket[tl.TicketID] = append(teamByTicket[tl.TicketID], tl.UserID)
	}

	now := time.Now()
	for _, tr := range ticketRows {
		techSet := map[string]bool{}
		if tr.AssignedTo != nil && strings.TrimSpace(*tr.AssignedTo) != "" {
			techSet[strings.TrimSpace(*tr.AssignedTo)] = true
		}
		for _, uid := range teamByTicket[tr.ID] {
			if strings.TrimSpace(uid) != "" {
				techSet[strings.TrimSpace(uid)] = true
			}
		}
		if len(techSet) == 0 {
			continue
		}

		isCompleted := strings.EqualFold(tr.Status, "finished") ||
			strings.EqualFold(tr.Status, "closed") ||
			strings.EqualFold(tr.Status, "resolved") ||
			strings.EqualFold(tr.WOStage, "completed") ||
			strings.EqualFold(tr.WOStage, "verified")

		var completedAt *time.Time
		if tr.VerifiedAt != nil {
			completedAt = tr.VerifiedAt
		} else if isCompleted && tr.UpdatedAt != nil {
			completedAt = tr.UpdatedAt
		}

		for techID := range techSet {
			acc := ensureAcc(techID)
			if acc == nil {
				continue
			}
			acc.row.TotalWO++
			switch strings.ToLower(tr.ClassificationID) {
			case "psb":
				acc.row.PSBCount++
			case "dismantle":
				acc.row.DismantleCount++
			default:
				acc.row.TroubleCount++
			}
			if isCompleted {
				acc.row.CompletedCount++
				if tr.CreatedAt != nil && completedAt != nil && completedAt.After(*tr.CreatedAt) {
					acc.totalDuration += completedAt.Sub(*tr.CreatedAt).Hours()
					acc.durationCount++
				}
			}
			if tr.SLADueAt != nil {
				refTime := now
				if isCompleted && completedAt != nil {
					refTime = *completedAt
				}
				if !refTime.After(*tr.SLADueAt) && isCompleted {
					acc.row.SLAMetCount++
				} else if refTime.After(*tr.SLADueAt) {
					acc.row.SLABreachedCount++
				}
			}
		}
	}

	// 2. Aggregate customer_installations (PSB reports)
	type instMetricRow struct {
		ID            string     `gorm:"column:id"`
		TechnicianID  *string    `gorm:"column:technician_id"`
		Status        string     `gorm:"column:status"`
		CreatedAt     time.Time  `gorm:"column:createdAt"`
		CompletedAt   *time.Time `gorm:"column:installation_completed_at"`
		ServiceReady  *time.Time `gorm:"column:service_ready_date"`
		UpdatedAt     time.Time  `gorm:"column:updatedAt"`
		CustAreaID    string     `gorm:"column:area_id"`
	}
	var instRows []instMetricRow
	iq := db.Table("customer_installations ci").
		Select("ci.id, ci.technician_id, ci.status, ci.createdAt, ci.installation_completed_at, ci.service_ready_date, ci.updatedAt, COALESCE(c.area_id, '') as area_id").
		Joins("LEFT JOIN customer c ON c.id COLLATE utf8mb4_unicode_ci = ci.customer_id COLLATE utf8mb4_unicode_ci").
		Where("ci.deleted_at IS NULL")
	if startAt != nil {
		iq = iq.Where("ci.createdAt >= ?", *startAt)
	}
	if endAt != nil {
		iq = iq.Where("ci.createdAt <= ?", *endAt)
	}
	if areaID != "" {
		iq = iq.Where("c.area_id = ?", areaID)
	}
	_ = iq.Scan(&instRows).Error

	type instTechLink struct {
		InstallationID string `gorm:"column:customer_installation_id"`
		TechnicianID   string `gorm:"column:technician_id"`
	}
	var instLinks []instTechLink
	_ = db.Table("installation_report_technicians").Select("customer_installation_id, technician_id").Scan(&instLinks).Error
	instByID := make(map[string][]string)
	for _, il := range instLinks {
		instByID[il.InstallationID] = append(instByID[il.InstallationID], il.TechnicianID)
	}

	for _, ir := range instRows {
		techSet := map[string]bool{}
		if ir.TechnicianID != nil && strings.TrimSpace(*ir.TechnicianID) != "" {
			techSet[strings.TrimSpace(*ir.TechnicianID)] = true
		}
		for _, tid := range instByID[ir.ID] {
			if strings.TrimSpace(tid) != "" {
				techSet[strings.TrimSpace(tid)] = true
			}
		}
		if len(techSet) == 0 {
			continue
		}

		isCompleted := ir.CompletedAt != nil ||
			strings.EqualFold(ir.Status, "completed") ||
			strings.EqualFold(ir.Status, "active") ||
			strings.EqualFold(ir.Status, "installed")
		compTime := ir.CompletedAt
		if compTime == nil && isCompleted {
			u := ir.UpdatedAt
			compTime = &u
		}

		for techID := range techSet {
			acc := ensureAcc(techID)
			if acc == nil {
				continue
			}
			acc.row.TotalWO++
			acc.row.PSBCount++
			if isCompleted {
				acc.row.CompletedCount++
				if compTime != nil && compTime.After(ir.CreatedAt) {
					acc.totalDuration += compTime.Sub(ir.CreatedAt).Hours()
					acc.durationCount++
				}
				if ir.ServiceReady != nil {
					if !compTime.After(ir.ServiceReady.Add(24 * time.Hour)) {
						acc.row.SLAMetCount++
					} else {
						acc.row.SLABreachedCount++
					}
				}
			}
		}
	}

	results := make([]TechnicianProductivityRow, 0, len(accMap))
	for _, acc := range accMap {
		if acc.durationCount > 0 {
			acc.row.AvgDurationHours = math.Round((acc.totalDuration/float64(acc.durationCount))*100) / 100
		}
		totalSLA := acc.row.SLAMetCount + acc.row.SLABreachedCount
		if totalSLA > 0 {
			acc.row.SLACompliancePct = math.Round((float64(acc.row.SLAMetCount)/float64(totalSLA))*1000) / 10
		} else if acc.row.CompletedCount > 0 {
			acc.row.SLACompliancePct = 100
		}
		results = append(results, acc.row)
	}

	sort.Slice(results, func(i, j int) bool {
		if results[i].TotalWO != results[j].TotalWO {
			return results[i].TotalWO > results[j].TotalWO
		}
		return results[i].TechnicianName < results[j].TechnicianName
	})

	if format == "xlsx" {
		headers := []string{
			"Nama Teknisi", "No. HP", "Total WO", "PSB", "Gangguan", "Dismantle",
			"Selesai", "Rata-rata Durasi (Jam)", "SLA Tercapai", "SLA Terlambat", "SLA (%)",
		}
		rows := make([][]string, 0, len(results))
		for _, r := range results {
			rows = append(rows, []string{
				r.TechnicianName,
				r.TechnicianPhone,
				fmt.Sprintf("%d", r.TotalWO),
				fmt.Sprintf("%d", r.PSBCount),
				fmt.Sprintf("%d", r.TroubleCount),
				fmt.Sprintf("%d", r.DismantleCount),
				fmt.Sprintf("%d", r.CompletedCount),
				fmt.Sprintf("%.2f", r.AvgDurationHours),
				fmt.Sprintf("%d", r.SLAMetCount),
				fmt.Sprintf("%d", r.SLABreachedCount),
				fmt.Sprintf("%.1f%%", r.SLACompliancePct),
			})
		}
		xlsxBytes, xErr := helpers.BuildSimpleXLSX("Produktivitas Teknisi", headers, rows)
		if xErr != nil {
			return helpers.ResponseUtils(c, http.StatusInternalServerError, false, "Gagal membuat file Excel", nil)
		}
		c.Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		c.Set("Content-Disposition", `attachment; filename="rekap_produktivitas_teknisi.xlsx"`)
		return c.Send(xlsxBytes)
	}

	if format == "csv" {
		var buf bytes.Buffer
		w := csv.NewWriter(&buf)
		_ = w.Write([]string{"Nama Teknisi", "Total WO", "PSB", "Gangguan", "Dismantle", "Selesai", "Avg Durasi (Jam)", "SLA Tercapai", "SLA Terlambat", "SLA (%)"})
		for _, r := range results {
			_ = w.Write([]string{
				r.TechnicianName,
				fmt.Sprintf("%d", r.TotalWO),
				fmt.Sprintf("%d", r.PSBCount),
				fmt.Sprintf("%d", r.TroubleCount),
				fmt.Sprintf("%d", r.DismantleCount),
				fmt.Sprintf("%d", r.CompletedCount),
				fmt.Sprintf("%.2f", r.AvgDurationHours),
				fmt.Sprintf("%d", r.SLAMetCount),
				fmt.Sprintf("%d", r.SLABreachedCount),
				fmt.Sprintf("%.1f", r.SLACompliancePct),
			})
		}
		w.Flush()
		c.Set("Content-Type", "text/csv; charset=utf-8")
		c.Set("Content-Disposition", `attachment; filename="rekap_produktivitas_teknisi.csv"`)
		return c.Send(buf.Bytes())
	}

	return helpers.ResponseUtils(c, http.StatusOK, true, "Rekap produktivitas teknisi berhasil dimuat", fiber.Map{
		"summary": fiber.Map{
			"technician_count": len(results),
			"start_date":       startStr,
			"end_date":         endStr,
		},
		"items": results,
	})
}

