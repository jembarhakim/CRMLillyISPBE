package entities

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// TopologyNode represents a hierarchical ISP physical/logical node:
// server -> router -> olt -> odc -> odp (NET-02 & NET-02B).
type TopologyNode struct {
	ID           string    `gorm:"column:id;type:varchar(191);primaryKey" json:"id"`
	ParentID     *string   `gorm:"column:parent_id;type:varchar(191);index:idx_topology_parent" json:"parent_id,omitempty"`
	NodeType     string    `gorm:"column:node_type;type:varchar(32);not null;index:idx_topology_type" json:"node_type"`
	Name         string    `gorm:"column:name;type:varchar(191);not null" json:"name"`
	Code         string    `gorm:"column:code;type:varchar(100);uniqueIndex;not null" json:"code"`
	AreaID       *string   `gorm:"column:area_id;type:varchar(191);index:idx_topology_area" json:"area_id,omitempty"`
	Latitude     *float64  `gorm:"column:latitude;type:double" json:"latitude,omitempty"`
	Longitude    *float64  `gorm:"column:longitude;type:double" json:"longitude,omitempty"`
	IPAddress    *string   `gorm:"column:ip_address;type:varchar(64)" json:"ip_address,omitempty"`
	TotalPorts   int       `gorm:"column:total_ports;type:int;not null;default:0" json:"total_ports"`
	UsedPorts    int       `gorm:"column:used_ports;type:int;not null;default:0" json:"used_ports"`
	DamagedPorts int       `gorm:"column:damaged_ports;type:int;not null;default:0" json:"damaged_ports"`
	Status       string    `gorm:"column:status;type:varchar(32);not null;default:'active'" json:"status"`
	Notes        *string   `gorm:"column:notes;type:text" json:"notes,omitempty"`
	CreatedAt    time.Time `gorm:"column:created_at;type:timestamp;default:current_timestamp" json:"created_at"`
	UpdatedAt    time.Time `gorm:"column:updated_at;type:timestamp;default:current_timestamp on update current_timestamp" json:"updated_at"`
}

func (TopologyNode) TableName() string {
	return "network_topology_nodes"
}

func (n *TopologyNode) BeforeCreate(_ *gorm.DB) error {
	if n.ID == "" {
		n.ID = uuid.New().String()
	}
	if n.Status == "" {
		n.Status = "active"
	}
	return nil
}

// AvailablePorts returns remaining assignable ODP/ODC ports.
func (n TopologyNode) AvailablePorts() int {
	avail := n.TotalPorts - n.UsedPorts - n.DamagedPorts
	if avail < 0 {
		return 0
	}
	return avail
}

// CapacityState returns "red", "yellow", or "green" indicator for map markers & capacity UI.
func (n TopologyNode) CapacityState() string {
	if n.TotalPorts <= 0 {
		return "green"
	}
	avail := n.AvailablePorts()
	if avail == 0 {
		return "red"
	}
	occupancy := float64(n.UsedPorts+n.DamagedPorts) / float64(n.TotalPorts)
	if occupancy >= 0.90 {
		return "red"
	}
	if occupancy >= 0.70 || avail <= 2 {
		return "yellow"
	}
	return "green"
}

// NetworkLink represents fiber optic cable path geometry between topology nodes (NET-03).
type NetworkLink struct {
	ID              string    `gorm:"column:id;type:varchar(191);primaryKey" json:"id"`
	Name            string    `gorm:"column:name;type:varchar(191);not null" json:"name"`
	LinkType        string    `gorm:"column:link_type;type:varchar(32);not null;default:'distribution'" json:"link_type"`
	FromNodeID      *string   `gorm:"column:from_node_id;type:varchar(191);index" json:"from_node_id,omitempty"`
	ToNodeID        *string   `gorm:"column:to_node_id;type:varchar(191);index" json:"to_node_id,omitempty"`
	CoreCount       int       `gorm:"column:core_count;type:int;not null;default:12" json:"core_count"`
	LengthMeters    float64   `gorm:"column:length_meters;type:double;not null;default:0" json:"length_meters"`
	Color           string    `gorm:"column:color;type:varchar(32);not null;default:'#2563eb'" json:"color"`
	CoordinatesJSON string    `gorm:"column:coordinates_json;type:longtext;not null" json:"coordinates_json"`
	Status          string    `gorm:"column:status;type:varchar(32);not null;default:'active'" json:"status"`
	Notes           *string   `gorm:"column:notes;type:text" json:"notes,omitempty"`
	CreatedAt       time.Time `gorm:"column:created_at;type:timestamp;default:current_timestamp" json:"created_at"`
	UpdatedAt       time.Time `gorm:"column:updated_at;type:timestamp;default:current_timestamp on update current_timestamp" json:"updated_at"`
}

func (NetworkLink) TableName() string {
	return "network_links"
}

func (l *NetworkLink) BeforeCreate(_ *gorm.DB) error {
	if l.ID == "" {
		l.ID = uuid.New().String()
	}
	if l.LinkType == "" {
		l.LinkType = "distribution"
	}
	if l.Color == "" {
		l.Color = "#2563eb"
	}
	if l.Status == "" {
		l.Status = "active"
	}
	return nil
}

// ONUReading captures optical power telemetry per customer ONU (NET-06).
type ONUReading struct {
	ID           string    `gorm:"column:id;type:varchar(191);primaryKey" json:"id"`
	CustomerID   string    `gorm:"column:customer_id;type:varchar(191);index:idx_onu_customer_time;not null" json:"customer_id"`
	ServiceID    *string   `gorm:"column:service_id;type:varchar(191);index" json:"service_id,omitempty"`
	NodeID       *string   `gorm:"column:node_id;type:varchar(191);index" json:"node_id,omitempty"`
	SerialNumber *string   `gorm:"column:serial_number;type:varchar(100)" json:"serial_number,omitempty"`
	RxPowerDBm   float64   `gorm:"column:rx_power_dbm;type:double;not null" json:"rx_power_dbm"`
	TxPowerDBm   *float64  `gorm:"column:tx_power_dbm;type:double" json:"tx_power_dbm,omitempty"`
	TemperatureC *float64  `gorm:"column:temperature_c;type:double" json:"temperature_c,omitempty"`
	VoltageV     *float64  `gorm:"column:voltage_v;type:double" json:"voltage_v,omitempty"`
	Status       string    `gorm:"column:status;type:varchar(32);not null;default:'normal';index" json:"status"`
	Source       string    `gorm:"column:source;type:varchar(32);not null;default:'manual'" json:"source"`
	Notes        *string   `gorm:"column:notes;type:text" json:"notes,omitempty"`
	RecordedAt   time.Time `gorm:"column:recorded_at;type:datetime(3);index:idx_onu_customer_time;not null" json:"recorded_at"`
	CreatedAt    time.Time `gorm:"column:created_at;type:timestamp;default:current_timestamp" json:"created_at"`
}

func (ONUReading) TableName() string {
	return "onu_readings"
}

func (r *ONUReading) BeforeCreate(_ *gorm.DB) error {
	if r.ID == "" {
		r.ID = uuid.New().String()
	}
	if r.RecordedAt.IsZero() {
		r.RecordedAt = time.Now()
	}
	if r.Source == "" {
		r.Source = "manual"
	}
	return nil
}

// OpticalAlertRule defines warning/critical optical thresholds and anti-spam cooldown (NET-07).
type OpticalAlertRule struct {
	ID                   string    `gorm:"column:id;type:varchar(191);primaryKey" json:"id"`
	Name                 string    `gorm:"column:name;type:varchar(191);not null" json:"name"`
	WarningThresholdDBm  float64   `gorm:"column:warning_threshold_dbm;type:double;not null;default:-25" json:"warning_threshold_dbm"`
	CriticalThresholdDBm float64   `gorm:"column:critical_threshold_dbm;type:double;not null;default:-28" json:"critical_threshold_dbm"`
	CooldownMinutes      int       `gorm:"column:cooldown_minutes;type:int;not null;default:120" json:"cooldown_minutes"`
	NotifyPhone          *string   `gorm:"column:notify_phone;type:varchar(64)" json:"notify_phone,omitempty"`
	NotifyTelegram       bool      `gorm:"column:notify_telegram;type:tinyint(1);not null;default:1" json:"notify_telegram"`
	IsActive             bool      `gorm:"column:is_active;type:tinyint(1);not null;default:1" json:"is_active"`
	UpdatedAt            time.Time `gorm:"column:updated_at;type:timestamp;default:current_timestamp on update current_timestamp" json:"updated_at"`
}

func (OpticalAlertRule) TableName() string {
	return "optical_alert_rules"
}

// OpticalAlertLog tracks dispatched optical alerts to enforce cooldown anti-spam (NET-07).
type OpticalAlertLog struct {
	ID         string    `gorm:"column:id;type:varchar(191);primaryKey" json:"id"`
	CustomerID string    `gorm:"column:customer_id;type:varchar(191);index:idx_optical_alert_customer_time;not null" json:"customer_id"`
	ReadingID  string    `gorm:"column:reading_id;type:varchar(191);not null" json:"reading_id"`
	RxPowerDBm float64   `gorm:"column:rx_power_dbm;type:double;not null" json:"rx_power_dbm"`
	Severity   string    `gorm:"column:severity;type:varchar(32);not null" json:"severity"`
	Channel    string    `gorm:"column:channel;type:varchar(32);not null" json:"channel"`
	SentAt     time.Time `gorm:"column:sent_at;type:datetime(3);index:idx_optical_alert_customer_time;not null" json:"sent_at"`
}

func (OpticalAlertLog) TableName() string {
	return "optical_alert_logs"
}

func (l *OpticalAlertLog) BeforeCreate(_ *gorm.DB) error {
	if l.ID == "" {
		l.ID = uuid.New().String()
	}
	if l.SentAt.IsZero() {
		l.SentAt = time.Now()
	}
	return nil
}

// MassIncident represents an outage event affecting a cluster/area/upstream node (NET-08 & NET-09).
type MassIncident struct {
	ID              string     `gorm:"column:id;type:varchar(191);primaryKey" json:"id"`
	Title           string     `gorm:"column:title;type:varchar(255);not null" json:"title"`
	RootNodeID      *string    `gorm:"column:root_node_id;type:varchar(191);index" json:"root_node_id,omitempty"`
	AreaID          *string    `gorm:"column:area_id;type:varchar(191);index" json:"area_id,omitempty"`
	MapName         *string    `gorm:"column:map_name;type:varchar(191);index" json:"map_name,omitempty"`
	Status          string     `gorm:"column:status;type:varchar(32);not null;default:'active';index" json:"status"`
	Severity        string     `gorm:"column:severity;type:varchar(32);not null;default:'major'" json:"severity"`
	AffectedCount   int        `gorm:"column:affected_count;type:int;not null;default:0" json:"affected_count"`
	MasterTicketID  *uint64    `gorm:"column:master_ticket_id;type:bigint unsigned;index" json:"master_ticket_id,omitempty"`
	ETAAt           *time.Time `gorm:"column:eta_at;type:datetime(3)" json:"eta_at,omitempty"`
	PublicMessage   *string    `gorm:"column:public_message;type:text" json:"public_message,omitempty"`
	CenterLat       *float64   `gorm:"column:center_lat;type:double" json:"center_lat,omitempty"`
	CenterLng       *float64   `gorm:"column:center_lng;type:double" json:"center_lng,omitempty"`
	RadiusMeters    int        `gorm:"column:radius_meters;type:int;not null;default:350" json:"radius_meters"`
	BroadcastSentAt *time.Time `gorm:"column:broadcast_sent_at;type:datetime(3)" json:"broadcast_sent_at,omitempty"`
	DetectedAt      time.Time  `gorm:"column:detected_at;type:datetime(3);not null" json:"detected_at"`
	ResolvedAt      *time.Time `gorm:"column:resolved_at;type:datetime(3)" json:"resolved_at,omitempty"`
	AutoDetected    bool       `gorm:"column:auto_detected;type:tinyint(1);not null;default:0" json:"auto_detected"`
	CreatedBy       *string    `gorm:"column:created_by;type:varchar(191)" json:"created_by,omitempty"`
	UpdatedAt       time.Time  `gorm:"column:updated_at;type:timestamp;default:current_timestamp on update current_timestamp" json:"updated_at"`
}

func (MassIncident) TableName() string {
	return "mass_incidents"
}

func (m *MassIncident) BeforeCreate(_ *gorm.DB) error {
	if m.ID == "" {
		m.ID = uuid.New().String()
	}
	if m.Status == "" {
		m.Status = "active"
	}
	if m.Severity == "" {
		m.Severity = "major"
	}
	if m.RadiusMeters <= 0 {
		m.RadiusMeters = 350
	}
	if m.DetectedAt.IsZero() {
		m.DetectedAt = time.Now()
	}
	return nil
}

// MassIncidentAffected stores individual devices/customers impacted by a mass incident.
type MassIncidentAffected struct {
	ID          string     `gorm:"column:id;type:varchar(191);primaryKey" json:"id"`
	IncidentID  string     `gorm:"column:incident_id;type:varchar(191);index:idx_mia_incident;not null" json:"incident_id"`
	CustomerID  *string    `gorm:"column:customer_id;type:varchar(191);index" json:"customer_id,omitempty"`
	DeviceIP    *string    `gorm:"column:device_ip;type:varchar(64);index" json:"device_ip,omitempty"`
	DeviceName  *string    `gorm:"column:device_name;type:varchar(191)" json:"device_name,omitempty"`
	Status      string     `gorm:"column:status;type:varchar(32);not null;default:'down'" json:"status"`
	DetectedAt  time.Time  `gorm:"column:detected_at;type:datetime(3);not null" json:"detected_at"`
	RecoveredAt *time.Time `gorm:"column:recovered_at;type:datetime(3)" json:"recovered_at,omitempty"`
}

func (MassIncidentAffected) TableName() string {
	return "mass_incident_affected"
}

func (a *MassIncidentAffected) BeforeCreate(_ *gorm.DB) error {
	if a.ID == "" {
		a.ID = uuid.New().String()
	}
	if a.Status == "" {
		a.Status = "down"
	}
	if a.DetectedAt.IsZero() {
		a.DetectedAt = time.Now()
	}
	return nil
}
