package mikrotik

import (
	"net/http"
	"strings"

	"skripsi-be/internal/audit"
	"skripsi-be/internal/config/database"
	"skripsi-be/internal/helpers"
	"skripsi-be/internal/models/entities"
	"skripsi-be/internal/network"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

type upsertCredentialRequest struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Vendor    string `json:"vendor"`
	Host      string `json:"host"`
	Port      int    `json:"port"`
	Username  string `json:"username"`
	Password  string `json:"password"`
	UseTLS    bool   `json:"use_tls"`
	IsDefault bool   `json:"is_default"`
	IsActive  *bool  `json:"is_active"`
	Notes     string `json:"notes"`
}

// ListRouterCredentials handles GET /api/admin/mikrotik/credentials (NET-01).
func (h *RouterOSHandler) ListRouterCredentials(c *fiber.Ctx) error {
	var creds []entities.RouterCredential
	if err := database.GetDB().Order("is_default DESC, created_at DESC").Find(&creds).Error; err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, "Gagal memuat kredensial router", nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Kredensial router berhasil dimuat", creds)
}

// UpsertRouterCredential handles POST /api/admin/mikrotik/credentials (NET-01).
func (h *RouterOSHandler) UpsertRouterCredential(c *fiber.Ctx) error {
	var req upsertCredentialRequest
	if err := c.BodyParser(&req); err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Body request tidak valid", nil)
	}

	req.Name = strings.TrimSpace(req.Name)
	req.Host = strings.TrimSpace(req.Host)
	req.Username = strings.TrimSpace(req.Username)
	req.Vendor = strings.ToLower(strings.TrimSpace(req.Vendor))
	if req.Vendor == "" {
		req.Vendor = "mikrotik"
	}
	if req.Vendor != "mikrotik" && req.Vendor != "radius" {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Vendor harus mikrotik atau radius", nil)
	}
	if req.Port <= 0 {
		if req.Vendor == "radius" {
			req.Port = 3799
		} else {
			req.Port = 8728
		}
	}
	if req.Name == "" || req.Host == "" || req.Username == "" {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Nama, host, dan username wajib diisi", nil)
	}

	db := database.GetDB()
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	var cred entities.RouterCredential
	isUpdate := strings.TrimSpace(req.ID) != ""
	if isUpdate {
		if err := db.First(&cred, "id = ?", strings.TrimSpace(req.ID)).Error; err != nil {
			return helpers.ResponseUtils(c, http.StatusNotFound, false, "Kredensial tidak ditemukan", nil)
		}
	} else if req.Password == "" {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Password wajib diisi untuk kredensial baru", nil)
	}

	if req.Password != "" {
		encrypted, err := network.EncryptSecret(req.Password)
		if err != nil {
			return helpers.ResponseUtils(c, http.StatusInternalServerError, false, "Gagal mengenkripsi password router", nil)
		}
		cred.EncryptedPassword = encrypted
	}

	cred.Name = req.Name
	cred.Vendor = req.Vendor
	cred.Host = req.Host
	cred.Port = req.Port
	cred.Username = req.Username
	cred.UseTLS = req.UseTLS
	cred.IsDefault = req.IsDefault
	cred.IsActive = isActive
	cred.Notes = strings.TrimSpace(req.Notes)

	err := db.Transaction(func(tx *gorm.DB) error {
		if cred.IsDefault {
			if err := tx.Model(&entities.RouterCredential{}).Where("1 = 1").Update("is_default", false).Error; err != nil {
				return err
			}
		}
		if isUpdate {
			return tx.Save(&cred).Error
		}
		return tx.Create(&cred).Error
	})
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, "Gagal menyimpan kredensial router", nil)
	}

	network.DefaultPool().Evict(cred.ID)
	action := audit.ActionCreate
	if isUpdate {
		action = audit.ActionUpdate
	}
	audit.RecordFromCtx(db, c, action, audit.EntityAccount, cred.ID, nil,
		map[string]any{"name": cred.Name, "vendor": cred.Vendor, "host": cred.Host, "port": cred.Port, "is_default": cred.IsDefault},
		map[string]any{"operation": "router_credential_upsert"})

	return helpers.ResponseUtils(c, http.StatusOK, true, "Kredensial router terenkripsi tersimpan", cred)
}

// DeleteRouterCredential handles DELETE /api/admin/mikrotik/credentials/:id (NET-01).
func (h *RouterOSHandler) DeleteRouterCredential(c *fiber.Ctx) error {
	id := strings.TrimSpace(c.Params("id"))
	if id == "" {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "ID kredensial wajib diisi", nil)
	}
	db := database.GetDB()
	var cred entities.RouterCredential
	if err := db.First(&cred, "id = ?", id).Error; err != nil {
		return helpers.ResponseUtils(c, http.StatusNotFound, false, "Kredensial tidak ditemukan", nil)
	}
	if err := db.Delete(&cred).Error; err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, "Gagal menghapus kredensial", nil)
	}
	network.DefaultPool().Evict(id)
	audit.RecordFromCtx(db, c, audit.ActionDelete, audit.EntityAccount, id,
		map[string]any{"name": cred.Name, "host": cred.Host}, nil,
		map[string]any{"operation": "router_credential_delete"})
	return helpers.ResponseUtils(c, http.StatusOK, true, "Kredensial router dihapus", nil)
}
