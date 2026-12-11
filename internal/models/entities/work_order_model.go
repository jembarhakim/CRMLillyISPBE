package entities

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// WorkOrderStatusLog records each state transition of a technician work order along with GPS coordinates (WO-05).
type WorkOrderStatusLog struct {
	ID         string    `gorm:"column:id;type:varchar(191);primaryKey" json:"id"`
	TicketID   uint64    `gorm:"column:ticket_id;not null;index:idx_wo_status_logs_ticket" json:"ticket_id"`
	FromStatus string    `gorm:"column:from_status;type:varchar(32);not null" json:"from_status"`
	ToStatus   string    `gorm:"column:to_status;type:varchar(32);not null" json:"to_status"`
	ChangedBy  string    `gorm:"column:changed_by;type:varchar(191);not null" json:"changed_by"`
	Reason     string    `gorm:"column:reason;type:text" json:"reason,omitempty"`
	Latitude   *float64  `gorm:"column:latitude;type:double" json:"latitude,omitempty"`
	Longitude  *float64  `gorm:"column:longitude;type:double" json:"longitude,omitempty"`
	CreatedAt  time.Time `gorm:"column:created_at;type:datetime(3);default:CURRENT_TIMESTAMP(3);index:idx_wo_status_logs_at" json:"created_at"`
}

func (WorkOrderStatusLog) TableName() string { return "work_order_status_logs" }

func (w *WorkOrderStatusLog) BeforeCreate(tx *gorm.DB) error {
	if w.ID == "" {
		w.ID = uuid.New().String()
	}
	if w.CreatedAt.IsZero() {
		w.CreatedAt = time.Now()
	}
	return nil
}

// WorkOrderAssignmentLog tracks assignment, reassignment, and rejection history for technician dispatch (WO-03).
type WorkOrderAssignmentLog struct {
	ID               string    `gorm:"column:id;type:varchar(191);primaryKey" json:"id"`
	TicketID         uint64    `gorm:"column:ticket_id;not null;index:idx_wo_assign_logs_ticket" json:"ticket_id"`
	Action           string    `gorm:"column:action;type:varchar(24);not null" json:"action"` // assign, reassign, reject
	FromTechnicianID *string   `gorm:"column:from_technician_id;type:varchar(191)" json:"from_technician_id,omitempty"`
	ToTechnicianID   *string   `gorm:"column:to_technician_id;type:varchar(191)" json:"to_technician_id,omitempty"`
	ActorID          string    `gorm:"column:actor_id;type:varchar(191);not null" json:"actor_id"`
	Reason           string    `gorm:"column:reason;type:text" json:"reason,omitempty"`
	CreatedAt        time.Time `gorm:"column:created_at;type:datetime(3);default:CURRENT_TIMESTAMP(3)" json:"created_at"`
}

func (WorkOrderAssignmentLog) TableName() string { return "work_order_assignment_logs" }

func (w *WorkOrderAssignmentLog) BeforeCreate(tx *gorm.DB) error {
	if w.ID == "" {
		w.ID = uuid.New().String()
	}
	if w.CreatedAt.IsZero() {
		w.CreatedAt = time.Now()
	}
	return nil
}

// WorkOrderSLAConfig defines SLA target duration and escalation lead window per classification and priority (WO-11).
type WorkOrderSLAConfig struct {
	ID                    string    `gorm:"column:id;type:varchar(191);primaryKey" json:"id"`
	ClassificationID      string    `gorm:"column:classification_id;type:varchar(24);not null;index:idx_wo_sla_class_prio" json:"classification_id"`
	Priority              string    `gorm:"column:priority;type:varchar(24);not null;default:'normal';index:idx_wo_sla_class_prio" json:"priority"`
	TargetHours           int       `gorm:"column:target_hours;type:int;not null;default:24" json:"target_hours"`
	EscalateBeforeMinutes int       `gorm:"column:escalate_before_minutes;type:int;not null;default:60" json:"escalate_before_minutes"`
	IsActive              bool      `gorm:"column:is_active;type:boolean;default:true" json:"is_active"`
	CreatedAt             time.Time `gorm:"column:created_at;type:datetime(3);default:CURRENT_TIMESTAMP(3)" json:"created_at"`
	UpdatedAt             time.Time `gorm:"column:updated_at;type:datetime(3);default:CURRENT_TIMESTAMP(3)" json:"updated_at"`
}

func (WorkOrderSLAConfig) TableName() string { return "work_order_sla_configs" }

func (w *WorkOrderSLAConfig) BeforeCreate(tx *gorm.DB) error {
	if w.ID == "" {
		w.ID = uuid.New().String()
	}
	return nil
}

// WorkOrderMaterialUsage links consumable stock deductions (itemskeluar) directly to a work order or PSB installation (INV-03).
type WorkOrderMaterialUsage struct {
	ID             string    `gorm:"column:id;type:varchar(191);primaryKey" json:"id"`
	TicketID       *uint64   `gorm:"column:ticket_id;index:idx_wo_mat_ticket" json:"ticket_id,omitempty"`
	InstallationID *string   `gorm:"column:installation_id;type:varchar(191);index:idx_wo_mat_inst" json:"installation_id,omitempty"`
	ItemsKeluarID  *string   `gorm:"column:items_keluar_id;type:varchar(64)" json:"items_keluar_id,omitempty"`
	ItemID         string    `gorm:"column:item_id;type:varchar(191);not null" json:"item_id"`
	Qty            int       `gorm:"column:qty;type:int;not null" json:"qty"`
	Unit           string    `gorm:"column:unit;type:varchar(24);not null;default:'PCS'" json:"unit"`
	Notes          string    `gorm:"column:notes;type:text" json:"notes,omitempty"`
	RecordedBy     string    `gorm:"column:recorded_by;type:varchar(191);not null" json:"recorded_by"`
	CreatedAt      time.Time `gorm:"column:created_at;type:datetime(3);default:CURRENT_TIMESTAMP(3)" json:"created_at"`
	Item           *Item     `gorm:"foreignKey:ItemID;references:ID" json:"item,omitempty"`
}

func (WorkOrderMaterialUsage) TableName() string { return "work_order_material_usages" }

func (w *WorkOrderMaterialUsage) BeforeCreate(tx *gorm.DB) error {
	if w.ID == "" {
		w.ID = uuid.New().String()
	}
	if w.CreatedAt.IsZero() {
		w.CreatedAt = time.Now()
	}
	return nil
}

