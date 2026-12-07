package audit

import (
	"encoding/json"
	"log"
	"strings"

	"skripsi-be/internal/models/entities"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

const (
	ActionCreate = "create"
	ActionUpdate = "update"
	ActionDelete = "delete"
)

const (
	EntityInvoice       = "invoice"
	EntityTransaction   = "transaction"
	EntityPayment       = "payment"
	EntityWorkOrder     = "work_order"
	EntityServiceStatus = "service_status"
	EntityAccount       = "account"
	EntityInventory     = "inventory"
)

// Entry represents a single append-only audit log entry.
type Entry struct {
	UserID    *string
	ActorName string
	ActorRole string
	Action    string
	Entity    string
	RecordID  string
	OldValue  any
	NewValue  any
	IPAddress string
	Metadata  map[string]any
}

// MarshalSnapshot serializes an entity or map into a JSON string for old/new audit columns.
func MarshalSnapshot(v any) *string {
	if v == nil {
		return nil
	}
	if raw, ok := v.(string); ok {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return nil
		}
		return &trimmed
	}
	data, err := json.Marshal(v)
	if err != nil {
		fallback := `{"serialization_error":"failed to encode snapshot"}`
		return &fallback
	}
	str := string(data)
	if str == "" || str == "null" {
		return nil
	}
	return &str
}

// Record inserts an append-only audit log entry. Safe when db is nil.
func Record(db *gorm.DB, entry Entry) error {
	if db == nil {
		return nil
	}
	action := strings.ToLower(strings.TrimSpace(entry.Action))
	entity := strings.ToLower(strings.TrimSpace(entry.Entity))
	if action == "" || entity == "" {
		return nil
	}

	var metaPtr *string
	if len(entry.Metadata) > 0 {
		metaPtr = MarshalSnapshot(entry.Metadata)
	}

	actorName := strings.TrimSpace(entry.ActorName)
	if actorName == "" {
		actorName = "system"
	}

	row := entities.AuditLog{
		UserID:    entry.UserID,
		ActorName: actorName,
		ActorRole: strings.TrimSpace(entry.ActorRole),
		Action:    action,
		Entity:    entity,
		RecordID:  strings.TrimSpace(entry.RecordID),
		OldValue:  MarshalSnapshot(entry.OldValue),
		NewValue:  MarshalSnapshot(entry.NewValue),
		IPAddress: strings.TrimSpace(entry.IPAddress),
		Metadata:  metaPtr,
	}

	if err := db.Create(&row).Error; err != nil {
		log.Printf("[audit] failed to persist audit log (%s %s %s): %v", action, entity, entry.RecordID, err)
		return err
	}
	return nil
}

// RecordFromCtx extracts actor identity and IP from Fiber context and writes an audit entry.
func RecordFromCtx(db *gorm.DB, c *fiber.Ctx, action, entity, recordID string, oldVal, newVal any, metadata map[string]any) {
	if db == nil {
		return
	}

	var userIDPtr *string
	var actorName, actorRole, ipAddr string

	if c != nil {
		ipAddr = c.IP()
		if uid, ok := c.Locals("user_id").(string); ok && strings.TrimSpace(uid) != "" {
			trimmed := strings.TrimSpace(uid)
			userIDPtr = &trimmed
			var user entities.User
			if err := db.Select("id", "name", "email").First(&user, "id = ?", trimmed).Error; err == nil {
				if strings.TrimSpace(user.Name) != "" {
					actorName = user.Name
				} else {
					actorName = user.Email
				}
			} else {
				actorName = trimmed
			}
		}
		if role, ok := c.Locals("role").(string); ok {
			actorRole = strings.TrimSpace(role)
		}
	}

	_ = Record(db, Entry{
		UserID:    userIDPtr,
		ActorName: actorName,
		ActorRole: actorRole,
		Action:    action,
		Entity:    entity,
		RecordID:  recordID,
		OldValue:  oldVal,
		NewValue:  newVal,
		IPAddress: ipAddr,
		Metadata:  metadata,
	})
}
