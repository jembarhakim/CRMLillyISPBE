package entities

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// LateFeeConfig configures overdue invoice penalty rules (PAY-04).
type LateFeeConfig struct {
	ID        string    `gorm:"column:id;type:varchar(191);primaryKey" json:"id"`
	FeeType   string    `gorm:"column:fee_type;type:varchar(32);not null;default:'fixed'" json:"fee_type"`
	FeeValue  float64   `gorm:"column:fee_value;type:double;not null;default:10000" json:"fee_value"`
	GraceDays int       `gorm:"column:grace_days;type:int;not null;default:3" json:"grace_days"`
	MaxFee    float64   `gorm:"column:max_fee;type:double;not null;default:50000" json:"max_fee"`
	PerDay    bool      `gorm:"column:per_day;type:tinyint(1);not null;default:0" json:"per_day"`
	IsActive  bool      `gorm:"column:is_active;type:tinyint(1);not null;default:0" json:"is_active"`
	UpdatedBy *string   `gorm:"column:updated_by;type:varchar(191)" json:"updated_by,omitempty"`
	UpdatedAt time.Time `gorm:"column:updated_at;type:timestamp;default:current_timestamp on update current_timestamp" json:"updated_at"`
}

func (LateFeeConfig) TableName() string {
	return "late_fee_configs"
}

// InvoiceLateFeeLog guarantees idempotent late fee application per invoice / day (PAY-04).
type InvoiceLateFeeLog struct {
	ID            string    `gorm:"column:id;type:varchar(191);primaryKey" json:"id"`
	InvoiceID     string    `gorm:"column:invoice_id;type:varchar(191);uniqueIndex:uniq_late_fee_invoice_date;not null" json:"invoice_id"`
	CustomerID    string    `gorm:"column:customer_id;type:varchar(191);index;not null" json:"customer_id"`
	FeeDate       string    `gorm:"column:fee_date;type:varchar(10);uniqueIndex:uniq_late_fee_invoice_date;not null" json:"fee_date"`
	DaysLate      int       `gorm:"column:days_late;type:int;not null;default:0" json:"days_late"`
	FeeAmount     float64   `gorm:"column:fee_amount;type:double;not null" json:"fee_amount"`
	InvoiceItemID *string   `gorm:"column:invoice_item_id;type:varchar(191)" json:"invoice_item_id,omitempty"`
	CreatedAt     time.Time `gorm:"column:created_at;type:timestamp;default:current_timestamp" json:"created_at"`
}

func (InvoiceLateFeeLog) TableName() string {
	return "invoice_late_fee_logs"
}

func (l *InvoiceLateFeeLog) BeforeCreate(_ *gorm.DB) error {
	if l.ID == "" {
		l.ID = uuid.New().String()
	}
	return nil
}

// BandwidthSample stores MRTG Rx/Tx bps time-series samples with 30-day retention (NET-10).
type BandwidthSample struct {
	ID            string    `gorm:"column:id;type:varchar(191);primaryKey" json:"id"`
	CustomerID    string    `gorm:"column:customer_id;type:varchar(191);index:idx_bw_customer_recorded;not null" json:"customer_id"`
	ServiceID     *string   `gorm:"column:service_id;type:varchar(191);index" json:"service_id,omitempty"`
	InterfaceName *string   `gorm:"column:interface_name;type:varchar(128)" json:"interface_name,omitempty"`
	RxBps         int64     `gorm:"column:rx_bps;type:bigint;not null;default:0" json:"rx_bps"`
	TxBps         int64     `gorm:"column:tx_bps;type:bigint;not null;default:0" json:"tx_bps"`
	Source        string    `gorm:"column:source;type:varchar(32);not null;default:'manual'" json:"source"`
	RecordedAt    time.Time `gorm:"column:recorded_at;type:datetime(3);index:idx_bw_customer_recorded;index:idx_bw_recorded_at;not null" json:"recorded_at"`
}

func (BandwidthSample) TableName() string {
	return "bandwidth_samples"
}

func (b *BandwidthSample) BeforeCreate(_ *gorm.DB) error {
	if b.ID == "" {
		b.ID = uuid.New().String()
	}
	if b.RecordedAt.IsZero() {
		b.RecordedAt = time.Now()
	}
	if b.Source == "" {
		b.Source = "manual"
	}
	return nil
}

// FAQArticle stores Knowledge Base & self-service troubleshooting articles (DSH-03).
type FAQArticle struct {
	ID                   string    `gorm:"column:id;type:varchar(191);primaryKey" json:"id"`
	Category             string    `gorm:"column:category;type:varchar(64);not null;index" json:"category"`
	Title                string    `gorm:"column:title;type:varchar(255);not null" json:"title"`
	Content              string    `gorm:"column:content;type:text;not null" json:"content"`
	Keywords             string    `gorm:"column:keywords;type:varchar(512);not null;default:''" json:"keywords"`
	TroubleshootingSteps string    `gorm:"column:troubleshooting_steps;type:longtext" json:"troubleshooting_steps"`
	SortOrder            int       `gorm:"column:sort_order;type:int;not null;default:0" json:"sort_order"`
	IsActive             bool      `gorm:"column:is_active;type:tinyint(1);not null;default:1" json:"is_active"`
	HelpfulCount         int       `gorm:"column:helpful_count;type:int;not null;default:0" json:"helpful_count"`
	CreatedAt            time.Time `gorm:"column:created_at;type:timestamp;default:current_timestamp" json:"created_at"`
	UpdatedAt            time.Time `gorm:"column:updated_at;type:timestamp;default:current_timestamp on update current_timestamp" json:"updated_at"`
}

func (FAQArticle) TableName() string {
	return "faq_articles"
}

func (f *FAQArticle) BeforeCreate(_ *gorm.DB) error {
	if f.ID == "" {
		f.ID = uuid.New().String()
	}
	if f.TroubleshootingSteps == "" {
		f.TroubleshootingSteps = "[]"
	}
	return nil
}

// LowStockAlertLog tracks daily low-stock notifications to prevent spam (INV-04).
type LowStockAlertLog struct {
	ID           string    `gorm:"column:id;type:varchar(191);primaryKey" json:"id"`
	ItemID       string    `gorm:"column:item_id;type:varchar(191);uniqueIndex:uniq_low_stock_item_date;not null" json:"item_id"`
	AlertDate    string    `gorm:"column:alert_date;type:varchar(10);uniqueIndex:uniq_low_stock_item_date;not null" json:"alert_date"`
	CurrentStock int       `gorm:"column:current_stock;type:int;not null" json:"current_stock"`
	MinimumStock int       `gorm:"column:minimum_stock;type:int;not null" json:"minimum_stock"`
	SentAt       time.Time `gorm:"column:sent_at;type:datetime(3);not null" json:"sent_at"`
}

func (LowStockAlertLog) TableName() string {
	return "low_stock_alert_logs"
}

func (l *LowStockAlertLog) BeforeCreate(_ *gorm.DB) error {
	if l.ID == "" {
		l.ID = uuid.New().String()
	}
	if l.SentAt.IsZero() {
		l.SentAt = time.Now()
	}
	return nil
}
