package entities

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type DudeDeviceStatus struct {
	ID          string     `json:"id" gorm:"primaryKey;type:varchar(36)"`
	Name        string     `json:"device_name" gorm:"type:varchar(255);not null"`
	DisplayName string     `json:"display_name" gorm:"type:varchar(255)"`
	IPAddress   string     `json:"ip_address" gorm:"type:varchar(45);not null;uniqueIndex"`
	MapName     string     `json:"map_name" gorm:"type:varchar(255);index"`
	Status      string     `json:"status" gorm:"type:varchar(100);not null"`
	CustomerID  *string    `json:"customer_id,omitempty" gorm:"column:customer_id;type:varchar(191);index"`
	UserName    string     `json:"user_name" gorm:"type:varchar(255)"`
	UserPhone   string     `json:"user_phone" gorm:"type:varchar(100)"`
	Address     string     `json:"address" gorm:"type:text"`
	Notes       string     `json:"notes" gorm:"type:text"`
	Latitude    *float64   `json:"latitude" gorm:"type:double"`
	Longitude   *float64   `json:"longitude" gorm:"type:double"`
	LastSeen    time.Time  `json:"last_seen"`
	LastDownAt  *time.Time `json:"last_down_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

func (d *DudeDeviceStatus) BeforeCreate(tx *gorm.DB) error {
	if d.ID == "" {
		d.ID = uuid.New().String()
	}
	return nil
}

func (DudeDeviceStatus) TableName() string {
	return "dude_device_statuses"
}
