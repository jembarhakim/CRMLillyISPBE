package entities

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// RouterCredential stores encrypted credentials for MikroTik or RADIUS controllers (NET-01).
type RouterCredential struct {
	ID                string    `gorm:"column:id;type:varchar(191);primaryKey" json:"id"`
	Name              string    `gorm:"column:name;type:varchar(191);not null" json:"name"`
	Vendor            string    `gorm:"column:vendor;type:varchar(32);not null;default:'mikrotik';index:idx_router_cred_vendor" json:"vendor"`
	Host              string    `gorm:"column:host;type:varchar(191);not null" json:"host"`
	Port              int       `gorm:"column:port;type:int;not null;default:8728" json:"port"`
	Username          string    `gorm:"column:username;type:varchar(191);not null" json:"username"`
	EncryptedPassword string    `gorm:"column:encrypted_password;type:text;not null" json:"-"`
	UseTLS            bool      `gorm:"column:use_tls;type:boolean;default:false" json:"use_tls"`
	IsDefault         bool      `gorm:"column:is_default;type:boolean;default:false;index:idx_router_cred_default" json:"is_default"`
	IsActive          bool      `gorm:"column:is_active;type:boolean;default:true" json:"is_active"`
	Notes             string    `gorm:"column:notes;type:text" json:"notes,omitempty"`
	CreatedAt         time.Time `gorm:"column:created_at;default:CURRENT_TIMESTAMP(3)" json:"created_at"`
	UpdatedAt         time.Time `gorm:"column:updated_at;default:CURRENT_TIMESTAMP(3)" json:"updated_at"`
}

func (RouterCredential) TableName() string { return "router_credentials" }

func (rc *RouterCredential) BeforeCreate(tx *gorm.DB) error {
	if rc.ID == "" {
		rc.ID = uuid.New().String()
	}
	return nil
}

// DeviceStatusLog records historical state transitions for monitored network devices (NET-04).
type DeviceStatusLog struct {
	ID             string    `gorm:"column:id;type:varchar(191);primaryKey" json:"id"`
	DeviceID       *string   `gorm:"column:device_id;type:varchar(191);index:idx_dev_status_log_dev" json:"device_id,omitempty"`
	DeviceName     string    `gorm:"column:device_name;type:varchar(191);not null" json:"device_name"`
	IPAddress      string    `gorm:"column:ip_address;type:varchar(64);not null;index:idx_dev_status_log_ip" json:"ip_address"`
	PreviousStatus string    `gorm:"column:previous_status;type:varchar(32)" json:"previous_status"`
	NewStatus      string    `gorm:"column:new_status;type:varchar(32);not null" json:"new_status"`
	Source         string    `gorm:"column:source;type:varchar(32);not null" json:"source"`
	AlertSent      bool      `gorm:"column:alert_sent;type:boolean;default:false" json:"alert_sent"`
	RecordedAt     time.Time `gorm:"column:recorded_at;type:datetime(3);not null;default:CURRENT_TIMESTAMP(3);index:idx_dev_status_log_at" json:"recorded_at"`
}

func (DeviceStatusLog) TableName() string { return "device_status_logs" }

func (l *DeviceStatusLog) BeforeCreate(tx *gorm.DB) error {
	if l.ID == "" {
		l.ID = uuid.New().String()
	}
	if l.RecordedAt.IsZero() {
		l.RecordedAt = time.Now()
	}
	return nil
}

// BackgroundJobLog records execution outcomes and failures from cmd/worker scheduled jobs (FND-03).
type BackgroundJobLog struct {
	ID           string    `gorm:"column:id;type:varchar(191);primaryKey" json:"id"`
	JobName      string    `gorm:"column:job_name;type:varchar(100);not null;index:idx_bg_job_name" json:"job_name"`
	Status       string    `gorm:"column:status;type:varchar(24);not null;index:idx_bg_job_status" json:"status"`
	Attempts     int       `gorm:"column:attempts;type:int;not null;default:1" json:"attempts"`
	DurationMs   int64     `gorm:"column:duration_ms;type:bigint;not null;default:0" json:"duration_ms"`
	Summary      string    `gorm:"column:summary;type:text" json:"summary,omitempty"`
	ErrorMessage *string   `gorm:"column:error_message;type:text" json:"error_message,omitempty"`
	StartedAt    time.Time `gorm:"column:started_at;type:datetime(3);not null" json:"started_at"`
	FinishedAt   time.Time `gorm:"column:finished_at;type:datetime(3);not null;index:idx_bg_job_finished" json:"finished_at"`
}

func (BackgroundJobLog) TableName() string { return "background_job_logs" }

func (b *BackgroundJobLog) BeforeCreate(tx *gorm.DB) error {
	if b.ID == "" {
		b.ID = uuid.New().String()
	}
	return nil
}
