package ticketapi

import (
	"net/http"
	"strings"
	"time"

	"skripsi-be/internal/helpers"

	"github.com/gofiber/fiber/v2"
)

type WOMapMarker struct {
	ID             uint64     `json:"id"`
	Title          string     `json:"title"`
	Status         string     `json:"status"`
	WOStage        string     `json:"wo_stage"`
	Priority       string     `json:"priority"`
	ScheduledAt    *time.Time `json:"scheduled_at,omitempty"`
	SLADueAt       *time.Time `json:"sla_due_at,omitempty"`
	IsOverdue      bool       `json:"is_overdue"`
	CustomerID     string     `json:"customer_id"`
	CustomerName   string     `json:"customer_name"`
	Address        string     `json:"address"`
	Latitude       float64    `json:"latitude"`
	Longitude      float64    `json:"longitude"`
	TechnicianID   *string    `json:"technician_id,omitempty"`
	TechnicianName *string    `json:"technician_name,omitempty"`
	MarkerColor    string     `json:"marker_color"`
}

type WOCalendarEvent struct {
	ID             uint64     `json:"id"`
	Title          string     `json:"title"`
	Date           string     `json:"date"` // YYYY-MM-DD
	ScheduledAt    time.Time  `json:"scheduled_at"`
	Status         string     `json:"status"`
	WOStage        string     `json:"wo_stage"`
	Priority       string     `json:"priority"`
	IsOverdue      bool       `json:"is_overdue"`
	CustomerName   string     `json:"customer_name"`
	Address        string     `json:"address"`
	AreaName       string     `json:"area_name"`
	TechnicianID   *string    `json:"technician_id,omitempty"`
	TechnicianName *string    `json:"technician_name,omitempty"`
	Color          string     `json:"color"`
}

func woColorByStatus(woStage, status string, isOverdue bool) string {
	if isOverdue && status != "finished" {
		return "#dc2626" // red
	}
	if status == "finished" || woStage == "verified" {
		return "#16a34a" // green
	}
	switch strings.ToLower(woStage) {
	case "completed":
		return "#0d9488" // teal
	case "in_progress":
		return "#7c3aed" // violet
	case "on_the_way":
		return "#2563eb" // blue
	case "assigned":
		return "#d97706" // amber
	case "rejected":
		return "#dc2626"
	default:
		return "#64748b" // slate
	}
}

// GetWOMapMarkers returns active work orders with customer/report GPS coordinates for Leaflet map overlay (WO-10).
func (h *Handler) GetWOMapMarkers(c *fiber.Ctx) error {
	db := h.svc.repo.DB
	type rawMarker struct {
		ID             uint64
		Title          string
		Status         string
		WOStage        string
		Priority       string
		ScheduledAt    *time.Time
		SLADueAt       *time.Time
		CustomerID     string
		CustomerName   string
		Address        string
		ReportLat      *float64
		ReportLng      *float64
		CustLat        *float64
		CustLng        *float64
		TechnicianID   *string
		TechnicianName *string
	}
	var rows []rawMarker
	query := db.Table("trouble_tickets t").
		Select(`t.id, t.title, t.status, t.wo_stage, t.priority, t.scheduled_at, t.sla_due_at,
		        t.customer_id, COALESCE(c.name, t.customer_id) AS customer_name, COALESCE(c.address, '') AS address,
		        t.report_latitude AS report_lat, t.report_longitude AS report_lng,
		        c.latitude AS cust_lat, c.longitude AS cust_lng,
		        t.assigned_to AS technician_id, u.name AS technician_name`).
		Joins("LEFT JOIN customer c ON c.id = t.customer_id").
		Joins("LEFT JOIN users u ON u.id = t.assigned_to").
		Where("t.status <> 'finished' AND t.wo_stage NOT IN ('verified','cancelled')")

	if stage := strings.TrimSpace(c.Query("wo_stage")); stage != "" {
		query = query.Where("t.wo_stage = ?", stage)
	}
	if techID := strings.TrimSpace(c.Query("technician_id")); techID != "" {
		query = query.Where("t.assigned_to = ?", techID)
	}
	if err := query.Order("t.created_at DESC").Limit(300).Scan(&rows).Error; err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, err.Error(), nil)
	}

	now := time.Now()
	markers := make([]WOMapMarker, 0, len(rows))
	for _, r := range rows {
		var lat, lng float64
		if r.ReportLat != nil && r.ReportLng != nil && *r.ReportLat != 0 && *r.ReportLng != 0 {
			lat, lng = *r.ReportLat, *r.ReportLng
		} else if r.CustLat != nil && r.CustLng != nil && *r.CustLat != 0 && *r.CustLng != 0 {
			lat, lng = *r.CustLat, *r.CustLng
		} else {
			continue
		}
		overdue := r.SLADueAt != nil && r.SLADueAt.Before(now) && r.Status != "finished"
		markers = append(markers, WOMapMarker{
			ID:             r.ID,
			Title:          r.Title,
			Status:         r.Status,
			WOStage:        r.WOStage,
			Priority:       r.Priority,
			ScheduledAt:    r.ScheduledAt,
			SLADueAt:       r.SLADueAt,
			IsOverdue:      overdue,
			CustomerID:     r.CustomerID,
			CustomerName:   r.CustomerName,
			Address:        r.Address,
			Latitude:       lat,
			Longitude:      lng,
			TechnicianID:   r.TechnicianID,
			TechnicianName: r.TechnicianName,
			MarkerColor:    woColorByStatus(r.WOStage, r.Status, overdue),
		})
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Marker peta WO aktif dimuat", markers)
}

// GetWOCalendar returns work orders scheduled within a date window grouped by day for calendar UI (WO-10).
func (h *Handler) GetWOCalendar(c *fiber.Ctx) error {
	db := h.svc.repo.DB
	now := time.Now()
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	end := start.AddDate(0, 1, 1)

	if sStr := strings.TrimSpace(c.Query("start")); sStr != "" {
		if parsed, err := time.Parse("2006-01-02", sStr); err == nil {
			start = parsed
		}
	}
	if eStr := strings.TrimSpace(c.Query("end")); eStr != "" {
		if parsed, err := time.Parse("2006-01-02", eStr); err == nil {
			end = parsed.Add(24 * time.Hour)
		}
	}

	type calRow struct {
		ID             uint64
		Title          string
		Status         string
		WOStage        string
		Priority       string
		ScheduledAt    *time.Time
		CreatedAt      *time.Time
		SLADueAt       *time.Time
		CustomerName   string
		Address        string
		AreaName       string
		TechnicianID   *string
		TechnicianName *string
	}
	var rows []calRow
	q := db.Table("trouble_tickets t").
		Select(`t.id, t.title, t.status, t.wo_stage, t.priority, t.scheduled_at, t.created_at, t.sla_due_at,
		        COALESCE(c.name, t.customer_id) AS customer_name, COALESCE(c.address, '') AS address,
		        COALESCE(a.name_subdistrict, '') AS area_name,
		        t.assigned_to AS technician_id, u.name AS technician_name`).
		Joins("LEFT JOIN customer c ON c.id = t.customer_id").
		Joins("LEFT JOIN areas a ON a.id = c.area_id").
		Joins("LEFT JOIN users u ON u.id = t.assigned_to").
		Where("COALESCE(t.scheduled_at, t.created_at) >= ? AND COALESCE(t.scheduled_at, t.created_at) < ?", start, end)

	if techID := strings.TrimSpace(c.Query("technician_id")); techID != "" {
		q = q.Where("t.assigned_to = ?", techID)
	}
	if woStage := strings.TrimSpace(c.Query("wo_stage")); woStage != "" {
		q = q.Where("t.wo_stage = ?", woStage)
	}

	if err := q.Order("COALESCE(t.scheduled_at, t.created_at) ASC").Scan(&rows).Error; err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, err.Error(), nil)
	}

	events := make([]WOCalendarEvent, 0, len(rows))
	byDay := make(map[string][]WOCalendarEvent)
	for _, r := range rows {
		when := now
		if r.ScheduledAt != nil {
			when = *r.ScheduledAt
		} else if r.CreatedAt != nil {
			when = *r.CreatedAt
		}
		day := when.Format("2006-01-02")
		overdue := r.SLADueAt != nil && r.SLADueAt.Before(now) && r.Status != "finished"
		ev := WOCalendarEvent{
			ID:             r.ID,
			Title:          r.Title,
			Date:           day,
			ScheduledAt:    when,
			Status:         r.Status,
			WOStage:        r.WOStage,
			Priority:       r.Priority,
			IsOverdue:      overdue,
			CustomerName:   r.CustomerName,
			Address:        r.Address,
			AreaName:       r.AreaName,
			TechnicianID:   r.TechnicianID,
			TechnicianName: r.TechnicianName,
			Color:          woColorByStatus(r.WOStage, r.Status, overdue),
		}
		events = append(events, ev)
		byDay[day] = append(byDay[day], ev)
	}

	return helpers.ResponseUtils(c, http.StatusOK, true, "Jadwal kalender Work Order dimuat", fiber.Map{
		"start":  start.Format("2006-01-02"),
		"end":    end.Format("2006-01-02"),
		"events": events,
		"by_day": byDay,
	})
}
