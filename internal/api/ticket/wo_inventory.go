package ticketapi

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"skripsi-be/internal/api/admin/topology"
	"skripsi-be/internal/audit"
	"skripsi-be/internal/helpers"
	"skripsi-be/internal/models/entities"
	"skripsi-be/internal/services"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

// AddTicketMaterials handles POST /api/tickets/:id/materials (INV-03).
func (h *Handler) AddTicketMaterials(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "ID tiket tidak valid", nil)
	}
	var req struct {
		Materials []struct {
			ItemID string `json:"item_id"`
			Qty    int    `json:"qty"`
			Unit   string `json:"unit"`
			Notes  string `json:"notes"`
		} `json:"materials"`
	}
	if err := c.BodyParser(&req); err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Body request tidak valid", nil)
	}

	var itemsToRecord []struct {
		ItemID string
		Qty    int
		Unit   string
		Notes  string
	}
	for _, m := range req.Materials {
		itemID := strings.TrimSpace(m.ItemID)
		if itemID == "" || m.Qty <= 0 {
			continue
		}
		unit := strings.TrimSpace(m.Unit)
		if unit == "" {
			unit = "PCS"
		}
		itemsToRecord = append(itemsToRecord, struct {
			ItemID string
			Qty    int
			Unit   string
			Notes  string
		}{
			ItemID: itemID,
			Qty:    m.Qty,
			Unit:   unit,
			Notes:  strings.TrimSpace(m.Notes),
		})
	}
	if len(itemsToRecord) == 0 {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Minimal satu material dengan jumlah > 0 wajib diisi", nil)
	}

	db := h.svc.repo.DB
	t, err := h.svc.repo.ByID(id)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusNotFound, false, "Tiket tidak ditemukan", nil)
	}
	if t.IsLocked {
		return helpers.ResponseUtils(c, http.StatusConflict, false, "Work order sudah diverifikasi dan dikunci", nil)
	}

	actorID, _ := c.Locals("user_id").(string)
	if actorID == "" {
		actorID = "system"
	}

	var createdUsages []entities.WorkOrderMaterialUsage
	var ikID string
	err = db.Transaction(func(tx *gorm.DB) error {
		notes := fmt.Sprintf("Pemakaian material Work Order #%d (%s)", id, t.Title)
		ik := entities.ItemsKeluar{
			Date:      time.Now(),
			Notes:     &notes,
			CreatedBy: actorID,
		}
		if err := tx.Create(&ik).Error; err != nil {
			return err
		}
		ikID = ik.ID

		for _, line := range itemsToRecord {
			var item entities.Item
			if err := tx.First(&item, "id = ?", line.ItemID).Error; err != nil {
				return fmt.Errorf("item katalog %s tidak ditemukan", line.ItemID)
			}
			lineNote := line.Notes
			if lineNote == "" {
				lineNote = fmt.Sprintf("WO #%d", id)
			}
			detail := entities.DetailItemsKeluar{
				IdKeluar:  ik.ID,
				ItemID:    line.ItemID,
				QtyKeluar: line.Qty,
				Unit:      line.Unit,
				Notes:     &lineNote,
			}
			if err := tx.Create(&detail).Error; err != nil {
				return err
			}
			ticketID := id
			usage := entities.WorkOrderMaterialUsage{
				TicketID:      &ticketID,
				ItemsKeluarID: &ik.ID,
				ItemID:        line.ItemID,
				Qty:           line.Qty,
				Unit:          line.Unit,
				Notes:         lineNote,
				RecordedBy:    actorID,
			}
			if err := tx.Create(&usage).Error; err != nil {
				return err
			}
			createdUsages = append(createdUsages, usage)
		}
		return nil
	})
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, err.Error(), nil)
	}

	audit.RecordFromCtx(db, c, audit.ActionCreate, audit.EntityInventory, ikID,
		nil, map[string]any{"ticket_id": id, "items_keluar_id": ikID, "count": len(createdUsages)},
		map[string]any{"operation": "wo_material_deduction"})

	return helpers.ResponseUtils(c, http.StatusCreated, true, "Pemakaian material berhasil dicatat & mengurangi stok", fiber.Map{
		"items_keluar_id": ikID,
		"materials":       createdUsages,
	})
}

// ListTicketMaterials handles GET /api/tickets/:id/materials (INV-03).
func (h *Handler) ListTicketMaterials(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "ID tiket tidak valid", nil)
	}
	var rows []entities.WorkOrderMaterialUsage
	if err := h.svc.repo.DB.Preload("Item").Where("ticket_id = ?", id).Order("created_at DESC").Find(&rows).Error; err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, "Gagal memuat daftar material work order", nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Daftar pemakaian material work order", rows)
}

// GetTicketCustomerAssets handles GET /api/tickets/:id/customer-assets (INV-03B / INV-03C).
func (h *Handler) GetTicketCustomerAssets(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "ID tiket tidak ditemukan", nil)
	}
	db := h.svc.repo.DB
	t, err := h.svc.repo.ByID(id)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusNotFound, false, "Tiket tidak ditemukan", nil)
	}

	var devices []entities.NetworkDevice
	_ = db.Where("customer_id = ?", t.CustomerID).Find(&devices).Error

	var macs []string
	var itemIDs []string
	for _, dev := range devices {
		if dev.MacAddress != nil && strings.TrimSpace(*dev.MacAddress) != "" {
			macs = append(macs, strings.TrimSpace(*dev.MacAddress))
		}
		if dev.AssetItemID != nil && strings.TrimSpace(*dev.AssetItemID) != "" {
			itemIDs = append(itemIDs, strings.TrimSpace(*dev.AssetItemID))
		}
	}

	var customerAssetItems []entities.AssetItem
	if len(itemIDs) > 0 || len(macs) > 0 {
		q := db.Preload("Asset")
		if len(itemIDs) > 0 && len(macs) > 0 {
			q = q.Where("id IN ? OR UPPER(mac_address) IN ?", itemIDs, toUpperSlice(macs))
		} else if len(itemIDs) > 0 {
			q = q.Where("id IN ?", itemIDs)
		} else {
			q = q.Where("UPPER(mac_address) IN ?", toUpperSlice(macs))
		}
		_ = q.Find(&customerAssetItems).Error
	}

	var inStockItems []entities.AssetItem
	_ = db.Preload("Asset").Where("status = ?", "in_stock").Order("updated_at DESC").Limit(100).Find(&inStockItems).Error

	return helpers.ResponseUtils(c, http.StatusOK, true, "Data perangkat pelanggan & stok router", fiber.Map{
		"network_devices":      devices,
		"customer_asset_items": customerAssetItems,
		"in_stock_items":       inStockItems,
	})
}

func toUpperSlice(in []string) []string {
	out := make([]string, 0, len(in))
	for _, v := range in {
		out = append(out, strings.ToUpper(v))
	}
	return out
}

// ReplaceTicketRouter handles POST /api/tickets/:id/replace-router (INV-03B).
func (h *Handler) ReplaceTicketRouter(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "ID tiket tidak valid", nil)
	}
	var req struct {
		OldAssetItemID string `json:"old_asset_item_id"`
		OldMACAddress  string `json:"old_mac_address"`
		OldStatus      string `json:"old_status"` // damaged or maintenance
		NewAssetItemID string `json:"new_asset_item_id"`
		SyncMikroTik   bool   `json:"sync_mikrotik"`
		Notes          string `json:"notes"`
	}
	if err := c.BodyParser(&req); err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Body request tidak valid", nil)
	}
	req.NewAssetItemID = strings.TrimSpace(req.NewAssetItemID)
	req.OldStatus = strings.ToLower(strings.TrimSpace(req.OldStatus))
	if req.OldStatus == "" {
		req.OldStatus = "damaged"
	}
	if req.OldStatus != "damaged" && req.OldStatus != "maintenance" {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "old_status harus 'damaged' atau 'maintenance'", nil)
	}
	if req.NewAssetItemID == "" {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "new_asset_item_id (router pengganti dari stok) wajib dipilih", nil)
	}

	db := h.svc.repo.DB
	t, err := h.svc.repo.ByID(id)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusNotFound, false, "Tiket tidak ditemukan", nil)
	}
	if t.IsLocked {
		return helpers.ResponseUtils(c, http.StatusConflict, false, "Work order sudah diverifikasi dan dikunci", nil)
	}

	actorID, _ := c.Locals("user_id").(string)
	if actorID == "" {
		actorID = "system"
	}

	var oldItem entities.AssetItem
	var hasOldItem bool
	var newItem entities.AssetItem
	var oldMACFound string

	err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.First(&newItem, "id = ?", req.NewAssetItemID).Error; err != nil {
			return fmt.Errorf("router pengganti tidak ditemukan di asset_items")
		}
		if newItem.Status != "in_stock" {
			return fmt.Errorf("router pengganti harus berstatus in_stock (saat ini: %s)", newItem.Status)
		}

		// Locate old asset item if specified or infer from customer's network_devices
		if strings.TrimSpace(req.OldAssetItemID) != "" {
			if err := tx.First(&oldItem, "id = ?", strings.TrimSpace(req.OldAssetItemID)).Error; err == nil {
				hasOldItem = true
			}
		} else if strings.TrimSpace(req.OldMACAddress) != "" {
			if err := tx.Where("UPPER(mac_address) = ?", strings.ToUpper(strings.TrimSpace(req.OldMACAddress))).First(&oldItem).Error; err == nil {
				hasOldItem = true
			}
		}

		var dev entities.NetworkDevice
		if err := tx.Where("customer_id = ?", t.CustomerID).Order("created_at DESC").First(&dev).Error; err == nil {
			if dev.MacAddress != nil {
				oldMACFound = *dev.MacAddress
			}
			if !hasOldItem && dev.AssetItemID != nil && *dev.AssetItemID != "" {
				if err := tx.First(&oldItem, "id = ?", *dev.AssetItemID).Error; err == nil {
					hasOldItem = true
				}
			} else if !hasOldItem && oldMACFound != "" {
				if err := tx.Where("UPPER(mac_address) = ?", strings.ToUpper(oldMACFound)).First(&oldItem).Error; err == nil {
					hasOldItem = true
				}
			}

			// Update network_devices to point to replacement router
			newMAC := newItem.MacAddress
			if err := tx.Model(&dev).Updates(map[string]any{
				"mac_address":   newMAC,
				"asset_item_id": newItem.ID,
			}).Error; err != nil {
				return err
			}
			if dev.CustomerInstallationID != nil && *dev.CustomerInstallationID != "" {
				_ = tx.Create(&entities.InstallationHistory{
					InstallationID: *dev.CustomerInstallationID,
					OldIP:          dev.IPStatic,
					OldMac:         dev.MacAddress,
					ChangeReason:   "router_broken",
					TicketID:       uint(id),
				}).Error
			}
		}
		if hasOldItem {
			if oldMACFound == "" {
				oldMACFound = oldItem.MacAddress
			}
			if err := tx.Model(&oldItem).Update("status", req.OldStatus).Error; err != nil {
				return err
			}
			inNote := fmt.Sprintf("Penarikan router lama WO #%d -> %s. %s", id, req.OldStatus, req.Notes)
			if err := tx.Create(&entities.TicketAssetTransaction{
				TroubleTicketID: id,
				AssetItemID:     oldItem.ID,
				TransactionType: "in",
				Notes:           &inNote,
				CreatedBy:       actorID,
			}).Error; err != nil {
				return err
			}
		}

		if err := tx.Model(&newItem).Update("status", "in_use").Error; err != nil {
			return err
		}
		outNote := fmt.Sprintf("Pemasangan router pengganti WO #%d (MAC %s). %s", id, newItem.MacAddress, req.Notes)
		if err := tx.Create(&entities.TicketAssetTransaction{
			TroubleTicketID: id,
			AssetItemID:     newItem.ID,
			TransactionType: "out",
			Notes:           &outNote,
			CreatedBy:       actorID,
		}).Error; err != nil {
			return err
		}

		// Also sync customer_services MAC address if active service exists
		_ = tx.Model(&entities.CustomerService{}).
			Where("customer_id = ? AND user_status = ?", t.CustomerID, "Active").
			Update("mac_address", newItem.MacAddress).Error

		return nil
	})
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, err.Error(), nil)
	}

	mikrotikStatus := "not_requested"
	if req.SyncMikroTik {
		mikrotikStatus = syncReplacedRouterOnMikroTik(oldMACFound, newItem.MacAddress)
	}

	audit.RecordFromCtx(db, c, audit.ActionUpdate, audit.EntityInventory, fmt.Sprintf("ticket-%d-router", id),
		map[string]any{"old_mac": oldMACFound, "old_status": req.OldStatus},
		map[string]any{"new_asset_item_id": newItem.ID, "new_mac": newItem.MacAddress, "mikrotik_sync": mikrotikStatus},
		map[string]any{"operation": "wo_replace_router", "ticket_id": id})

	return helpers.ResponseUtils(c, http.StatusOK, true, "Penggantian router berhasil dicatat", fiber.Map{
		"old_mac":              oldMACFound,
		"old_status":           req.OldStatus,
		"new_asset_item_id":    newItem.ID,
		"new_mac":              newItem.MacAddress,
		"mikrotik_sync_status": mikrotikStatus,
	})
}

func syncReplacedRouterOnMikroTik(oldMAC, newMAC string) string {
	client := services.GetSharedRouterOSAPI()
	if client == nil {
		return "skipped (RouterOS API belum terhubung)"
	}
	if err := client.EnsureConnected(); err != nil {
		return "skipped (RouterOS API offline: " + err.Error() + ")"
	}
	if strings.TrimSpace(oldMAC) == "" || strings.TrimSpace(newMAC) == "" {
		return "skipped (MAC lama/baru kosong)"
	}

	var updated []string
	if leases, err := client.Command("/ip/dhcp-server/lease/print", "?mac-address="+strings.ToUpper(oldMAC)); err == nil {
		for _, l := range leases {
			if rowID := l[".id"]; rowID != "" {
				if _, setErr := client.Command("/ip/dhcp-server/lease/set", "=.id="+rowID, "=mac-address="+strings.ToUpper(newMAC)); setErr == nil {
					updated = append(updated, "dhcp_lease:"+rowID)
				}
			}
		}
	}
	if bindings, err := client.Command("/ip/hotspot/ip-binding/print", "?mac-address="+strings.ToUpper(oldMAC)); err == nil {
		for _, b := range bindings {
			if rowID := b[".id"]; rowID != "" {
				if _, setErr := client.Command("/ip/hotspot/ip-binding/set", "=.id="+rowID, "=mac-address="+strings.ToUpper(newMAC)); setErr == nil {
					updated = append(updated, "ip_binding:"+rowID)
				}
			}
		}
	}
	if len(updated) == 0 {
		return "connected (tidak ada lease/binding lama ditemukan di MikroTik)"
	}
	return "synced (" + strings.Join(updated, ", ") + ")"
}

// DismantleReturnAssets handles POST /api/tickets/:id/dismantle-return (INV-03C).
func (h *Handler) DismantleReturnAssets(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "ID tiket tidak valid", nil)
	}
	var req struct {
		DeactivateServices bool `json:"deactivate_services"`
		Items              []struct {
			AssetItemID     string `json:"asset_item_id"`
			MACAddress      string `json:"mac_address"`
			TargetStatus    string `json:"target_status"` // in_stock, maintenance, damaged
			AdaptorReturned bool   `json:"adaptor_returned"`
			Notes           string `json:"notes"`
		} `json:"items"`
	}
	if err := c.BodyParser(&req); err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Body request tidak valid", nil)
	}
	if len(req.Items) == 0 {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Minimal satu aset yang ditarik wajib dikonfirmasi", nil)
	}

	db := h.svc.repo.DB
	t, err := h.svc.repo.ByID(id)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusNotFound, false, "Tiket tidak ditemukan", nil)
	}
	if t.IsLocked {
		return helpers.ResponseUtils(c, http.StatusConflict, false, "Work order sudah diverifikasi dan dikunci", nil)
	}

	actorID, _ := c.Locals("user_id").(string)
	if actorID == "" {
		actorID = "system"
	}

	var returnedIDs []string
	err = db.Transaction(func(tx *gorm.DB) error {
		for _, itemIn := range req.Items {
			targetStatus := strings.ToLower(strings.TrimSpace(itemIn.TargetStatus))
			if targetStatus == "" {
				targetStatus = "in_stock"
			}
			if targetStatus != "in_stock" && targetStatus != "maintenance" && targetStatus != "damaged" {
				return fmt.Errorf("target_status '%s' tidak valid (gunakan in_stock, maintenance, atau damaged)", targetStatus)
			}

			var assetItem entities.AssetItem
			var findErr error
			if strings.TrimSpace(itemIn.AssetItemID) != "" {
				findErr = tx.First(&assetItem, "id = ?", strings.TrimSpace(itemIn.AssetItemID)).Error
			} else if strings.TrimSpace(itemIn.MACAddress) != "" {
				macUpper := strings.ToUpper(strings.TrimSpace(itemIn.MACAddress))
				findErr = tx.Where("UPPER(mac_address) = ? OR UPPER(mac_sticker) = ?", macUpper, macUpper).First(&assetItem).Error
			} else {
				return fmt.Errorf("asset_item_id atau mac_address wajib diisi")
			}
			if findErr != nil {
				return fmt.Errorf("aset yang ditarik (%s/%s) tidak ditemukan", itemIn.AssetItemID, itemIn.MACAddress)
			}

			if err := tx.Model(&assetItem).Update("status", targetStatus).Error; err != nil {
				return err
			}
			adaptorText := "Adaptor tidak disertakan"
			if itemIn.AdaptorReturned {
				adaptorText = "Adaptor dikembalikan"
			}
			note := fmt.Sprintf("Dismantle WO #%d (%s) -> %s. %s", id, adaptorText, targetStatus, strings.TrimSpace(itemIn.Notes))
			if err := tx.Create(&entities.TicketAssetTransaction{
				TroubleTicketID: id,
				AssetItemID:     assetItem.ID,
				TransactionType: "in",
				Notes:           &note,
				CreatedBy:       actorID,
			}).Error; err != nil {
				return err
			}
			returnedIDs = append(returnedIDs, assetItem.ID)
		}

		if req.DeactivateServices {
			var servicesList []entities.CustomerService
			_ = tx.Where("customer_id = ? AND user_status = ?", t.CustomerID, "Active").Find(&servicesList).Error
			for _, svc := range servicesList {
				if svc.ODPNodeID != nil && *svc.ODPNodeID != "" {
					_ = topology.ReleaseODPPort(tx, *svc.ODPNodeID)
				}
			}
			_ = tx.Model(&entities.CustomerService{}).
				Where("customer_id = ? AND user_status = ?", t.CustomerID, "Active").
				Updates(map[string]any{"user_status": "Inactive", "odp_node_id": nil}).Error
		}
		return nil
	})
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, err.Error(), nil)
	}

	audit.RecordFromCtx(db, c, audit.ActionUpdate, audit.EntityInventory, fmt.Sprintf("ticket-%d-dismantle", id),
		nil, map[string]any{"returned_asset_item_ids": returnedIDs, "deactivated_services": req.DeactivateServices},
		map[string]any{"operation": "wo_dismantle_return", "ticket_id": id})

	return helpers.ResponseUtils(c, http.StatusOK, true, "Penarikan aset dismantle berhasil dicatat", fiber.Map{
		"returned_count":          len(returnedIDs),
		"returned_asset_item_ids": returnedIDs,
	})
}

