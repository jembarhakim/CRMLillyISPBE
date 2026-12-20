package ticketapi

import (
	"errors"
	"fmt"
	"log"
	"skripsi-be/internal/helpers"
	"skripsi-be/internal/models/entities"
	"skripsi-be/internal/notifications"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type CreateFromDudeDeviceRequest struct {
	DeviceID           string  `json:"device_id"`
	Title              string  `json:"title"`
	Description        *string `json:"description"`
	Priority           string  `json:"priority"`
	AssignToTechnician *bool   `json:"assign_to_technician"`
	TechnicianID       *string `json:"technician_id"`
}

// ListDudeDownDevices handles GET /api/tickets/dude-down-devices?map_name=...
func (h *Handler) ListDudeDownDevices(c *fiber.Ctx) error {
	mapName := strings.TrimSpace(c.Query("map_name"))
	q := h.svc.repo.DB.Model(&entities.DudeDeviceStatus{}).
		Where("LOWER(status) IN ?", []string{"down", "offline"})
	if mapName != "" && !strings.EqualFold(mapName, "all") {
		if mapName == "__unmapped__" {
			q = q.Where("COALESCE(TRIM(map_name), '') = ''")
		} else {
			q = q.Where("map_name = ?", mapName)
		}
	}

	var devices []entities.DudeDeviceStatus
	if err := q.Order("COALESCE(last_down_at, last_seen) DESC, name ASC").Find(&devices).Error; err != nil {
		return helpers.ResponseUtils(c, fiber.StatusInternalServerError, false, "Gagal memuat perangkat down dari The Dude", nil)
	}

	type mapSummary struct {
		MapName string `json:"map_name"`
		Count   int64  `json:"count"`
	}
	var maps []mapSummary
	_ = h.svc.repo.DB.Model(&entities.DudeDeviceStatus{}).
		Select("COALESCE(NULLIF(TRIM(map_name), ''), '__unmapped__') AS map_name, COUNT(*) AS count").
		Where("LOWER(status) IN ?", []string{"down", "offline"}).
		Group("COALESCE(NULLIF(TRIM(map_name), ''), '__unmapped__')").
		Order("count DESC, map_name ASC").
		Scan(&maps).Error

	return helpers.ResponseUtils(c, fiber.StatusOK, true, "Daftar perangkat down berhasil dimuat", fiber.Map{
		"devices": devices,
		"maps":    maps,
	})
}

// CreateFromDudeDevice handles POST /api/tickets/from-dude-device
func (h *Handler) CreateFromDudeDevice(c *fiber.Ctx) error {
	var req CreateFromDudeDeviceRequest
	if err := c.BodyParser(&req); err != nil {
		return helpers.ResponseUtils(c, fiber.StatusBadRequest, false, "Body request tidak valid", nil)
	}
	req.DeviceID = strings.TrimSpace(req.DeviceID)
	if req.DeviceID == "" {
		return helpers.ResponseUtils(c, fiber.StatusBadRequest, false, "device_id wajib diisi", nil)
	}

	db := h.svc.repo.DB
	var device entities.DudeDeviceStatus
	if err := db.First(&device, "id = ?", req.DeviceID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return helpers.ResponseUtils(c, fiber.StatusNotFound, false, "Perangkat The Dude tidak ditemukan", nil)
		}
		return helpers.ResponseUtils(c, fiber.StatusInternalServerError, false, "Gagal memuat data perangkat", nil)
	}

	customerID, err := resolveOrCreateCustomerForDudeDevice(db, &device)
	if err != nil {
		return helpers.ResponseUtils(c, fiber.StatusBadRequest, false, err.Error(), nil)
	}

	deviceLabel := strings.TrimSpace(device.DisplayName)
	if deviceLabel == "" {
		deviceLabel = strings.TrimSpace(device.Name)
	}
	mapLabel := strings.TrimSpace(device.MapName)
	if mapLabel == "" {
		mapLabel = "default"
	}

	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = fmt.Sprintf("[Perangkat Down] %s (%s) - Map %s", deviceLabel, device.IPAddress, mapLabel)
	}

	var descText string
	if req.Description != nil && strings.TrimSpace(*req.Description) != "" {
		descText = strings.TrimSpace(*req.Description)
	} else {
		downTime := "-"
		if device.LastDownAt != nil {
			downTime = device.LastDownAt.Format("2006-01-02 15:04:05")
		}
		coordText := "-"
		if device.Latitude != nil && device.Longitude != nil {
			coordText = fmt.Sprintf("%.6f, %.6f", *device.Latitude, *device.Longitude)
		}
		descText = fmt.Sprintf(
			"Tiket gangguan dari pemantauan The Dude.\nMap: %s\nPerangkat: %s\nIP: %s\nStatus: %s\nPemilik: %s (%s)\nAlamat: %s\nKoordinat: %s\nWaktu Down: %s",
			mapLabel,
			deviceLabel,
			device.IPAddress,
			device.Status,
			device.UserName,
			device.UserPhone,
			device.Address,
			coordText,
			downTime,
		)
	}

	priority := strings.ToLower(strings.TrimSpace(req.Priority))
	if priority == "" {
		priority = "high"
	}

	assignToTech := req.AssignToTechnician == nil || *req.AssignToTechnician

	csRoleID, err := h.svc.repo.RoleIDByName(string(entities.AssignCS))
	if err != nil || csRoleID == "" {
		return helpers.ResponseUtils(c, fiber.StatusInternalServerError, false, "Role Customer Service tidak ditemukan", nil)
	}

	now := time.Now()
	due := ComputeSLADueAt(db, entities.ClassificationGangguan, priority, now)
	ticket := entities.TroubleTicket{
		CustomerID:       customerID,
		Title:            title,
		Description:      &descText,
		Status:           "unfinished",
		ClassificationID: entities.ClassificationGangguan,
		CurrentAssignee:  csRoleID,
		WOStage:          "open",
		Priority:         priority,
		ReportLatitude:   device.Latitude,
		ReportLongitude:  device.Longitude,
		SLADueAt:         &due,
	}

	if err := h.svc.repo.Create(&ticket); err != nil {
		return helpers.ResponseUtils(c, fiber.StatusInternalServerError, false, "Gagal membuat tiket: "+err.Error(), nil)
	}
	notifications.QueueTicketCreated(db, &ticket)

	if assignToTech {
		updated, err := h.svc.AssignTechnician(ticket.ID)
		if err != nil {
			log.Printf("[dude-ticket] failed to auto-assign technician for ticket %d: %v", ticket.ID, err)
		} else {
			ticket = *updated
			if req.TechnicianID != nil && strings.TrimSpace(*req.TechnicianID) != "" {
				techID := strings.TrimSpace(*req.TechnicianID)
				ticket.AssignedTo = &techID
			}
			ticket.WOStage = "assigned"
			_ = h.svc.repo.Save(&ticket)
		}
	}

	return helpers.ResponseUtils(c, fiber.StatusCreated, true, "Tiket berhasil dibuat dari perangkat The Dude", fiber.Map{
		"ticket":      ticket,
		"customer_id": customerID,
		"device":      device,
	})
}

func resolveOrCreateCustomerForDudeDevice(db *gorm.DB, device *entities.DudeDeviceStatus) (string, error) {
	if device.CustomerID != nil && strings.TrimSpace(*device.CustomerID) != "" {
		var existing entities.Customer
		if err := db.Where("id = ? AND deleted_at IS NULL", strings.TrimSpace(*device.CustomerID)).First(&existing).Error; err == nil {
			return existing.ID, nil
		}
	}

	userName := strings.TrimSpace(device.UserName)
	if userName == "" {
		return "", errors.New("perangkat belum memiliki data pelanggan/pemilik; lengkapi nama pemilik pada Peta Pelanggan terlebih dahulu")
	}

	var matched entities.Customer
	if phone := strings.TrimSpace(device.UserPhone); phone != "" {
		if err := db.Where("phone = ? AND deleted_at IS NULL", phone).First(&matched).Error; err == nil {
			_ = db.Model(device).Update("customer_id", matched.ID).Error
			device.CustomerID = &matched.ID
			return matched.ID, nil
		}
	}
	if err := db.Where("LOWER(TRIM(name)) = LOWER(?) AND deleted_at IS NULL", userName).First(&matched).Error; err == nil {
		_ = db.Model(device).Update("customer_id", matched.ID).Error
		device.CustomerID = &matched.ID
		return matched.ID, nil
	}

	var areaID string
	_ = db.Table("areas").Select("id").Limit(1).Scan(&areaID).Error

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte("lillynet"), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("gagal membuat kredensial pelanggan: %w", err)
	}

	cust := entities.Customer{
		Name:               userName,
		Phone:              strings.TrimSpace(device.UserPhone),
		Address:            strings.TrimSpace(device.Address),
		AreaID:             areaID,
		ServiceRequestDate: time.Now().Format("2006-01-02"),
		Password:           string(hashedPassword),
		MustChangePassword: true,
		IsInternet:         "yes",
		IsCollaborator:     "no",
	}
	if device.Latitude != nil {
		cust.Latitude = *device.Latitude
	}
	if device.Longitude != nil {
		cust.Longitude = *device.Longitude
	}

	omits := []string{"SalesRepresentativeID", "CompanyID"}
	if areaID == "" {
		omits = append(omits, "AreaID")
	}
	if err := db.Omit(omits...).Create(&cust).Error; err != nil {
		return "", fmt.Errorf("gagal menyimpan data pelanggan: %w", err)
	}

	_ = db.Model(device).Update("customer_id", cust.ID).Error
	device.CustomerID = &cust.ID
	return cust.ID, nil
}
