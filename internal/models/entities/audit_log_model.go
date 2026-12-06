package entities

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var ErrAuditLogImmutable = errors.New("audit_logs is append-only and immutable")

// AuditLog records an immutable trail of create, update, and delete actions
// on critical operational entities (invoices, transactions, work orders, etc.).
type AuditLog struct {
	ID        string    `gorm:"column:id;type:varchar(191);primaryKey" json:"id"`
	UserID    *string   `gorm:"column:user_id;type:varchar(191);index:idx_audit_logs_user_id" json:"user_id,omitempty"`
	ActorName string    `gorm:"column:actor_name;type:varchar(191)" json:"actor_name"`
	ActorRole string    `gorm:"column:actor_role;type:varchar(64)" json:"actor_role,omitempty"`
	Action    string    `gorm:"column:action;type:varchar(32);not null;index:idx_audit_logs_action" json:"action"`
	Entity    string    `gorm:"column:entity;type:varchar(64);not null;index:idx_audit_logs_entity" json:"entity"`
	RecordID  string    `gorm:"column:record_id;type:varchar(191);not null;index:idx_audit_logs_record_id" json:"record_id"`
	OldValue  *string   `gorm:"column:old_value;type:longtext" json:"old_value,omitempty"`
	NewValue  *string   `gorm:"column:new_value;type:longtext" json:"new_value,omitempty"`
	IPAddress string    `gorm:"column:ip_address;type:varchar(64)" json:"ip_address,omitempty"`
	Metadata  *string   `gorm:"column:metadata;type:text" json:"metadata,omitempty"`
	CreatedAt time.Time `gorm:"column:created_at;type:datetime(3);not null;default:CURRENT_TIMESTAMP(3);index:idx_audit_logs_created_at" json:"created_at"`
	User      *User     `gorm:"foreignKey:UserID;references:ID;constraint:OnDelete:SET NULL" json:"user,omitempty"`
}

func (AuditLog) TableName() string {
	return "audit_logs"
}

func (a *AuditLog) BeforeCreate(tx *gorm.DB) error {
	if a.ID == "" {
		a.ID = uuid.New().String()
	}
	if a.CreatedAt.IsZero() {
		a.CreatedAt = time.Now()
	}
	return nil
}

// BeforeUpdate prevents modifying existing audit log entries.
func (a *AuditLog) BeforeUpdate(tx *gorm.DB) error {
	return ErrAuditLogImmutable
}

// BeforeDelete prevents deleting existing audit log entries.
func (a *AuditLog) BeforeDelete(tx *gorm.DB) error {
	return ErrAuditLogImmutable
}
