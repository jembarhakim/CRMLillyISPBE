package customer

import (
	"net/http"
	"strings"

	"skripsi-be/internal/audit"
	"skripsi-be/internal/config/database"
	"skripsi-be/internal/helpers"
	"skripsi-be/internal/models/entities"
	"skripsi-be/internal/services"

	"github.com/gofiber/fiber/v2"
)

type customerIsolationRequest struct {
	Action string `json:"action"`
	Reason string `json:"reason"`
}

func validateCustomerIsolationRequest(req customerIsolationRequest) (string, string, string) {
	action := strings.ToLower(strings.TrimSpace(req.Action))
	reason := strings.TrimSpace(req.Reason)
	if action != "isolate" && action != "restore" {
		return "", "", "action must be isolate or restore"
	}
	if len([]rune(reason)) < 3 {
		return "", "", "Alasan isolir atau pemulihan wajib diisi (minimal 3 karakter)"
	}
	return action, reason, ""
}

// ExecuteCustomerIsolation handles POST /api/admin/customer/:id/isolation (PAY-07).
func (h AdminCustomerHandlerStruct) ExecuteCustomerIsolation(c *fiber.Ctx) error {
	customerID := strings.TrimSpace(c.Params("id"))
	if customerID == "" {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Customer ID is required", nil)
	}

	var req customerIsolationRequest
	if err := c.BodyParser(&req); err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Invalid request body", nil)
	}
	action, reason, errMsg := validateCustomerIsolationRequest(req)
	if errMsg != "" {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, errMsg, nil)
	}

	userID, _ := c.Locals("user_id").(string)
	if strings.TrimSpace(userID) == "" {
		return helpers.ResponseUtils(c, http.StatusUnauthorized, false, "User session is missing", nil)
	}

	db := database.GetDB()
	var cust entities.Customer
	if err := db.Select("id", "name").Where("deleted_at IS NULL").First(&cust, "id = ?", customerID).Error; err != nil {
		return helpers.ResponseUtils(c, http.StatusNotFound, false, "Pelanggan tidak ditemukan", nil)
	}

	var devices []entities.NetworkDevice
	if err := db.Where("customer_id = ?", customerID).Find(&devices).Error; err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, "Gagal memuat perangkat pelanggan", nil)
	}

	macSet := make(map[string]struct{})
	macList := make([]string, 0, len(devices))
	for _, dev := range devices {
		if dev.MacAddress == nil {
			continue
		}
		mac := strings.ToUpper(strings.TrimSpace(*dev.MacAddress))
		if mac == "" {
			continue
		}
		if _, exists := macSet[mac]; !exists {
			macSet[mac] = struct{}{}
			macList = append(macList, mac)
		}
	}
	if len(macList) == 0 {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Perangkat jaringan pelanggan harus memiliki alamat MAC", nil)
	}

	bindingType := "regular"
	if action == "restore" {
		bindingType = "bypassed"
	}

	router := services.GetSharedRouterOSAPI()
	if router == nil || !router.IsConnected() {
		logEntry := entities.CustomerIsolationLog{
			CustomerID:   customerID,
			Action:       action,
			Reason:       reason,
			MacAddresses: strings.Join(macList, ", "),
			Result:       "failed: RouterOS API is not connected",
			PerformedBy:  userID,
		}
		_ = db.Create(&logEntry).Error
		audit.RecordFromCtx(db, c, audit.ActionUpdate, audit.EntityServiceStatus, customerID, nil, logEntry,
			map[string]any{"operation": "customer_manual_" + action, "status": "router_disconnected"})
		return helpers.ResponseUtils(c, http.StatusServiceUnavailable, false, "RouterOS API belum terhubung", logEntry)
	}

	var errs []string
	succeeded := 0
	for _, mac := range macList {
		if err := router.SetHotspotIPBindingType(mac, bindingType); err != nil {
			errs = append(errs, mac+": "+err.Error())
		} else {
			succeeded++
		}
	}

	resultText := "success"
	if len(errs) > 0 {
		resultText = strings.Join(errs, "; ")
	}
	logEntry := entities.CustomerIsolationLog{
		CustomerID:   customerID,
		Action:       action,
		Reason:       reason,
		MacAddresses: strings.Join(macList, ", "),
		Result:       resultText,
		PerformedBy:  userID,
	}
	if err := db.Create(&logEntry).Error; err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, "Gagal menyimpan riwayat isolir", nil)
	}

	_ = db.Preload("User").First(&logEntry, "id = ?", logEntry.ID).Error
	audit.RecordFromCtx(db, c, audit.ActionUpdate, audit.EntityServiceStatus, customerID, nil, logEntry,
		map[string]any{"operation": "customer_manual_" + action, "succeeded": succeeded, "total_macs": len(macList)})

	if len(errs) > 0 {
		return helpers.ResponseUtils(c, http.StatusBadGateway, false, "Sebagian/seluruh eksekusi MikroTik gagal: "+resultText, logEntry)
	}

	return helpers.ResponseUtils(c, http.StatusOK, true, "Aksi isolir pelanggan berhasil dijalankan", logEntry)
}

// ListCustomerIsolationLogs handles GET /api/admin/customer/:id/isolation-logs (PAY-07).
func (h AdminCustomerHandlerStruct) ListCustomerIsolationLogs(c *fiber.Ctx) error {
	customerID := strings.TrimSpace(c.Params("id"))
	if customerID == "" {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Customer ID is required", nil)
	}

	var logs []entities.CustomerIsolationLog
	if err := database.GetDB().
		Preload("User").
		Where("customer_id = ?", customerID).
		Order("created_at DESC").
		Limit(100).
		Find(&logs).Error; err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, "Gagal memuat riwayat isolir pelanggan", nil)
	}

	return helpers.ResponseUtils(c, http.StatusOK, true, "Riwayat isolir pelanggan berhasil dimuat", logs)
}
