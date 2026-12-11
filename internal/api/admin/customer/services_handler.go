package customer

import (
	"net/http"
	"strings"

	"skripsi-be/internal/audit"
	"skripsi-be/internal/config/database"
	"skripsi-be/internal/helpers"
	"skripsi-be/internal/models/entities"

	"github.com/gofiber/fiber/v2"
)

type customerServiceInput struct {
	ProductID         *string `json:"product_id"`
	DeviceID          *string `json:"device_id"`
	RouterID          *string `json:"router_id"`
	ODPCode           *string `json:"odp_code"`
	ServiceLabel      *string `json:"service_label"`
	IPAddress         *string `json:"ip_address"`
	MACAddress        *string `json:"mac_address"`
	UserLogin         *string `json:"user_login"`
	Password          *string `json:"password"`
	UserStatus        string  `json:"user_status"`
	InstallationNotes *string `json:"installation_notes"`
}

func cleanPtr(v *string) *string {
	if v == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*v)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func normalizeCustomerServiceStatus(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "active":
		return "Active", true
	case "inactive":
		return "Inactive", true
	case "suspended":
		return "Suspended", true
	case "pending":
		return "Pending", true
	default:
		return "", false
	}
}

func sanitizeCustomerServiceForAudit(svc entities.CustomerService) map[string]any {
	hasPassword := svc.Password != nil && strings.TrimSpace(*svc.Password) != ""
	return map[string]any{
		"id":                 svc.ID,
		"customer_id":        svc.CustomerID,
		"product_id":         svc.ProductID,
		"device_id":          svc.DeviceID,
		"router_id":          svc.RouterID,
		"odp_code":           svc.ODPCode,
		"service_label":      svc.ServiceLabel,
		"ip_address":         svc.IPAddress,
		"mac_address":        svc.MACAddress,
		"user_login":         svc.UserLogin,
		"user_status":        svc.UserStatus,
		"installation_notes": svc.InstallationNotes,
		"has_password":       hasPassword,
	}
}

// ListCustomerServices handles GET /api/admin/customer/:id/services (FND-04).
func (h AdminCustomerHandlerStruct) ListCustomerServices(c *fiber.Ctx) error {
	customerID := strings.TrimSpace(c.Params("id"))
	if customerID == "" {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Customer ID is required", nil)
	}
	var items []entities.CustomerService
	if err := database.GetDB().
		Preload("Product").
		Preload("NetworkDevice").
		Preload("NetworkDevice.Product").
		Where("customer_id = ?", customerID).
		Order("created_at DESC").
		Find(&items).Error; err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, "Gagal memuat daftar layanan pelanggan", nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Daftar layanan pelanggan berhasil dimuat", items)
}

// CreateCustomerService handles POST /api/admin/customer/:id/services (FND-04).
func (h AdminCustomerHandlerStruct) CreateCustomerService(c *fiber.Ctx) error {
	customerID := strings.TrimSpace(c.Params("id"))
	if customerID == "" {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Customer ID is required", nil)
	}

	var req customerServiceInput
	if err := c.BodyParser(&req); err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Invalid request body", nil)
	}

	db := database.GetDB()
	var cust entities.Customer
	if err := db.Select("id").Where("deleted_at IS NULL").First(&cust, "id = ?", customerID).Error; err != nil {
		return helpers.ResponseUtils(c, http.StatusNotFound, false, "Pelanggan tidak ditemukan", nil)
	}

	status := "Active"
	if strings.TrimSpace(req.UserStatus) != "" {
		normalized, ok := normalizeCustomerServiceStatus(req.UserStatus)
		if !ok {
			return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Status layanan harus salah satu dari: Active, Inactive, Suspended, Pending", nil)
		}
		status = normalized
	}

	svc := entities.CustomerService{
		CustomerID:        customerID,
		ProductID:         cleanPtr(req.ProductID),
		DeviceID:          cleanPtr(req.DeviceID),
		RouterID:          cleanPtr(req.RouterID),
		ODPCode:           cleanPtr(req.ODPCode),
		ServiceLabel:      cleanPtr(req.ServiceLabel),
		IPAddress:         cleanPtr(req.IPAddress),
		MACAddress:        cleanPtr(req.MACAddress),
		UserLogin:         cleanPtr(req.UserLogin),
		Password:          cleanPtr(req.Password),
		UserStatus:        status,
		InstallationNotes: cleanPtr(req.InstallationNotes),
	}
	if err := db.Create(&svc).Error; err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, "Gagal menambah titik layanan pelanggan", nil)
	}

	_ = db.Preload("Product").Preload("NetworkDevice").First(&svc, "id = ?", svc.ID).Error
	audit.RecordFromCtx(db, c, audit.ActionCreate, audit.EntityServiceStatus, svc.ID, nil, sanitizeCustomerServiceForAudit(svc),
		map[string]any{"operation": "customer_service_create", "customer_id": customerID})
	return helpers.ResponseUtils(c, http.StatusCreated, true, "Titik layanan pelanggan berhasil ditambahkan", svc)
}

// UpdateCustomerService handles PUT /api/admin/customer/:id/services/:serviceId (FND-04).
func (h AdminCustomerHandlerStruct) UpdateCustomerService(c *fiber.Ctx) error {
	customerID := strings.TrimSpace(c.Params("id"))
	serviceID := strings.TrimSpace(c.Params("serviceId"))
	if customerID == "" || serviceID == "" {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Customer ID dan Service ID wajib diisi", nil)
	}

	var req customerServiceInput
	if err := c.BodyParser(&req); err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Invalid request body", nil)
	}

	db := database.GetDB()
	var svc entities.CustomerService
	if err := db.First(&svc, "id = ? AND customer_id = ?", serviceID, customerID).Error; err != nil {
		return helpers.ResponseUtils(c, http.StatusNotFound, false, "Layanan pelanggan tidak ditemukan", nil)
	}
	before := svc

	if req.ProductID != nil {
		svc.ProductID = cleanPtr(req.ProductID)
	}
	if req.RouterID != nil {
		svc.RouterID = cleanPtr(req.RouterID)
	}
	if req.ODPCode != nil {
		svc.ODPCode = cleanPtr(req.ODPCode)
	}
	if req.ServiceLabel != nil {
		svc.ServiceLabel = cleanPtr(req.ServiceLabel)
	}
	if req.IPAddress != nil {
		svc.IPAddress = cleanPtr(req.IPAddress)
	}
	if req.MACAddress != nil {
		svc.MACAddress = cleanPtr(req.MACAddress)
	}
	if req.UserLogin != nil {
		svc.UserLogin = cleanPtr(req.UserLogin)
	}
	if strings.TrimSpace(req.UserStatus) != "" {
		normalized, ok := normalizeCustomerServiceStatus(req.UserStatus)
		if !ok {
			return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Status layanan harus salah satu dari: Active, Inactive, Suspended, Pending", nil)
		}
		svc.UserStatus = normalized
	}
	if req.InstallationNotes != nil {
		svc.InstallationNotes = cleanPtr(req.InstallationNotes)
	}

	if err := db.Save(&svc).Error; err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, "Gagal memperbarui layanan pelanggan", nil)
	}
	_ = db.Preload("Product").Preload("NetworkDevice").First(&svc, "id = ?", svc.ID).Error
	audit.RecordFromCtx(db, c, audit.ActionUpdate, audit.EntityServiceStatus, svc.ID, sanitizeCustomerServiceForAudit(before), sanitizeCustomerServiceForAudit(svc),
		map[string]any{"operation": "customer_service_update", "customer_id": customerID})
	return helpers.ResponseUtils(c, http.StatusOK, true, "Layanan pelanggan berhasil diperbarui", svc)
}
