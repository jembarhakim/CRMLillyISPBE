package dude_status

import (
	"strings"
	"time"

	"skripsi-be/internal/models/entities"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type StatusRepository interface {
	Upsert(DeviceStatus) error
	List() ([]entities.DudeDeviceStatus, error)
	ListImported() ([]entities.DudeDeviceStatus, error)
	SyncDeviceNames(map[string]string) (int, error)
	ImportDevices([]entities.DudeDeviceStatus) (ImportResult, error)
	DeleteMap(string) (int64, error)
	UpdateDetails(string, UpdateDeviceDetailsRequest) (entities.DudeDeviceStatus, error)
}

type StatusLogRepository interface {
	GetByIP(ipAddress string) (*entities.DudeDeviceStatus, error)
	AppendStatusLog(entry entities.DeviceStatusLog) error
	ListStatusLogs(ipAddress string, limit int) ([]entities.DeviceStatusLog, error)
}

type DownDeviceRepository interface {
	ListDownByMap(mapName string) ([]entities.DudeDeviceStatus, error)
}

type ImportResult struct {
	Created int `json:"created"`
	Updated int `json:"updated"`
	Total   int `json:"total"`
}

type gormStatusRepository struct {
	db *gorm.DB
}

func NewStatusRepository(db *gorm.DB) StatusRepository {
	return &gormStatusRepository{db: db}
}

func (r *gormStatusRepository) Upsert(status DeviceStatus) error {
	now := time.Now()
	device := entities.DudeDeviceStatus{
		Name:      status.DeviceName,
		IPAddress: status.IPAddress,
		MapName:   status.MapName,
		Status:    status.Status,
		LastSeen:  now,
	}
	if isDownStatus(status.Status) {
		device.LastDownAt = &now
	}

	updates := clause.AssignmentColumns([]string{"name", "last_seen"})
	if status.MapName != "" {
		updates = append(updates, clause.Assignment{
			Column: clause.Column{Name: "map_name"},
			Value:  status.MapName,
		})
	}
	if isDownStatus(status.Status) {
		updates = append(updates, clause.Assignment{
			Column: clause.Column{Name: "last_down_at"},
			Value: gorm.Expr(
				"CASE WHEN LOWER(status) IN (?, ?) THEN COALESCE(last_down_at, ?) ELSE ? END",
				"down", "offline", now, now,
			),
		})
	} else if isUpStatus(status.Status) {
		updates = append(updates, clause.Assignment{
			Column: clause.Column{Name: "last_down_at"},
			Value:  nil,
		})
	}
	updates = append(updates, clause.AssignmentColumns([]string{"status", "updated_at"})...)

	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "ip_address"}},
		DoUpdates: updates,
	}).Create(&device).Error
}

func isDownStatus(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "down", "offline":
		return true
	default:
		return false
	}
}

func isUpStatus(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "up", "online", "ok":
		return true
	default:
		return false
	}
}

func (r *gormStatusRepository) List() ([]entities.DudeDeviceStatus, error) {
	var devices []entities.DudeDeviceStatus
	err := r.db.Order("name ASC").Find(&devices).Error
	return devices, err
}

func (r *gormStatusRepository) ListImported() ([]entities.DudeDeviceStatus, error) {
	var devices []entities.DudeDeviceStatus
	err := r.db.Where("map_name <> ''").Order("name ASC").Find(&devices).Error
	return devices, err
}

func (r *gormStatusRepository) SyncDeviceNames(namesByIP map[string]string) (int, error) {
	if len(namesByIP) == 0 {
		return 0, nil
	}

	updated := 0
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var devices []entities.DudeDeviceStatus
		if err := tx.Find(&devices).Error; err != nil {
			return err
		}
		for i := range devices {
			ip := normalizeRouterOSDeviceAddress(devices[i].IPAddress)
			name, exists := namesByIP[ip]
			if !exists || devices[i].Name == name {
				continue
			}
			if err := tx.Model(&devices[i]).Update("name", name).Error; err != nil {
				return err
			}
			updated++
		}
		return nil
	})
	return updated, err
}

func (r *gormStatusRepository) ImportDevices(devices []entities.DudeDeviceStatus) (ImportResult, error) {
	result := ImportResult{Total: len(devices)}
	if len(devices) == 0 {
		return result, nil
	}

	err := r.db.Transaction(func(tx *gorm.DB) error {
		addresses := make([]string, 0, len(devices))
		for _, device := range devices {
			addresses = append(addresses, device.IPAddress)
		}

		var existing []entities.DudeDeviceStatus
		if err := tx.Select("ip_address", "status", "last_down_at").Where("ip_address IN ?", addresses).Find(&existing).Error; err != nil {
			return err
		}
		result.Updated = len(existing)
		result.Created = len(devices) - result.Updated

		now := time.Now()
		existingByAddress := make(map[string]entities.DudeDeviceStatus, len(existing))
		for _, device := range existing {
			existingByAddress[device.IPAddress] = device
		}
		for i := range devices {
			devices[i].LastSeen = now
			previous := existingByAddress[devices[i].IPAddress]
			devices[i].LastDownAt = lastDownAtForImport(
				devices[i].Status,
				previous.Status,
				previous.LastDownAt,
				now,
			)
		}
		if err := tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "ip_address"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"name",
				"map_name",
				"status",
				"last_seen",
				"last_down_at",
				"updated_at",
			}),
		}).Create(&devices).Error; err != nil {
			return err
		}
		if mapName := strings.TrimSpace(devices[0].MapName); mapName != "" {
			return tx.Where("map_name = ? AND ip_address NOT IN ?", mapName, addresses).
				Delete(&entities.DudeDeviceStatus{}).Error
		}
		return nil
	})
	return result, err
}

func (r *gormStatusRepository) DeleteMap(mapName string) (int64, error) {
	result := r.db.Where("map_name = ?", mapName).Delete(&entities.DudeDeviceStatus{})
	return result.RowsAffected, result.Error
}

func lastDownAtForImport(status, previousStatus string, previousLastDownAt *time.Time, now time.Time) *time.Time {
	if isUpStatus(status) {
		return nil
	}
	if !isDownStatus(status) {
		return previousLastDownAt
	}
	if isDownStatus(previousStatus) && previousLastDownAt != nil {
		return previousLastDownAt
	}
	return &now
}

func (r *gormStatusRepository) UpdateDetails(id string, details UpdateDeviceDetailsRequest) (entities.DudeDeviceStatus, error) {
	var device entities.DudeDeviceStatus
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.First(&device, "id = ?", id).Error; err != nil {
			return err
		}

		updates := map[string]interface{}{
			"user_name":  details.UserName,
			"user_phone": details.UserPhone,
			"address":    details.Address,
			"notes":      details.Notes,
			"latitude":   details.Latitude,
			"longitude":  details.Longitude,
		}
		if details.DisplayName != nil {
			updates["display_name"] = *details.DisplayName
		}

		syncToCustomer := details.SyncToCustomer == nil || *details.SyncToCustomer
		if details.CustomerID != nil {
			cid := strings.TrimSpace(*details.CustomerID)
			if cid == "" {
				updates["customer_id"] = nil
			} else {
				var existing entities.Customer
				if err := tx.Where("id = ? AND deleted_at IS NULL", cid).First(&existing).Error; err != nil {
					return err
				}
				updates["customer_id"] = existing.ID
			}
		} else if syncToCustomer && strings.TrimSpace(details.UserName) != "" {
			customerID, err := syncCustomerFromDudeDevice(tx, &device, details)
			if err != nil {
				return err
			}
			if customerID != "" {
				updates["customer_id"] = customerID
			}
		}

		if err := tx.Model(&device).Updates(updates).Error; err != nil {
			return err
		}
		return tx.First(&device, "id = ?", id).Error
	})
	return device, err
}

func syncCustomerFromDudeDevice(tx *gorm.DB, device *entities.DudeDeviceStatus, details UpdateDeviceDetailsRequest) (string, error) {
	if device.CustomerID != nil && strings.TrimSpace(*device.CustomerID) != "" {
		var existing entities.Customer
		if err := tx.Where("id = ? AND deleted_at IS NULL", *device.CustomerID).First(&existing).Error; err == nil {
			custUpdates := map[string]interface{}{
				"name":    details.UserName,
				"phone":   details.UserPhone,
				"address": details.Address,
			}
			if details.Latitude != nil && details.Longitude != nil {
				custUpdates["latitude"] = *details.Latitude
				custUpdates["longitude"] = *details.Longitude
			}
			if details.AreaID != nil && strings.TrimSpace(*details.AreaID) != "" {
				custUpdates["area_id"] = strings.TrimSpace(*details.AreaID)
			}
			if err := tx.Model(&existing).Updates(custUpdates).Error; err != nil {
				return "", err
			}
			return existing.ID, nil
		}
	}

	var matched entities.Customer
	if phone := strings.TrimSpace(details.UserPhone); phone != "" {
		if err := tx.Where("phone = ? AND deleted_at IS NULL", phone).First(&matched).Error; err == nil {
			return matched.ID, nil
		}
	}
	if err := tx.Where("LOWER(TRIM(name)) = LOWER(?) AND deleted_at IS NULL", strings.TrimSpace(details.UserName)).First(&matched).Error; err == nil {
		return matched.ID, nil
	}

	areaID := ""
	if details.AreaID != nil {
		areaID = strings.TrimSpace(*details.AreaID)
	}
	if areaID == "" {
		_ = tx.Table("areas").Select("id").Limit(1).Scan(&areaID).Error
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte("lillynet"), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}

	cust := entities.Customer{
		Name:               strings.TrimSpace(details.UserName),
		Phone:              strings.TrimSpace(details.UserPhone),
		Address:            strings.TrimSpace(details.Address),
		AreaID:             areaID,
		ServiceRequestDate: time.Now().Format("2006-01-02"),
		Password:           string(hashedPassword),
		MustChangePassword: true,
		IsInternet:         "yes",
		IsCollaborator:     "no",
	}
	if details.Latitude != nil {
		cust.Latitude = *details.Latitude
	}
	if details.Longitude != nil {
		cust.Longitude = *details.Longitude
	}

	omits := []string{"SalesRepresentativeID", "CompanyID"}
	if areaID == "" {
		omits = append(omits, "AreaID")
	}
	if err := tx.Omit(omits...).Create(&cust).Error; err != nil {
		return "", err
	}
	return cust.ID, nil
}

func (r *gormStatusRepository) ListDownByMap(mapName string) ([]entities.DudeDeviceStatus, error) {
	var devices []entities.DudeDeviceStatus
	q := r.db.Where("LOWER(status) IN ?", []string{"down", "offline"})
	if trimmed := strings.TrimSpace(mapName); trimmed != "" && !strings.EqualFold(trimmed, "all") {
		if trimmed == "__unmapped__" {
			q = q.Where("COALESCE(TRIM(map_name), '') = ''")
		} else {
			q = q.Where("map_name = ?", trimmed)
		}
	}
	err := q.Order("COALESCE(last_down_at, last_seen) DESC, name ASC").Find(&devices).Error
	return devices, err
}

func (r *gormStatusRepository) GetByIP(ipAddress string) (*entities.DudeDeviceStatus, error) {
	var device entities.DudeDeviceStatus
	err := r.db.Where("ip_address = ?", ipAddress).First(&device).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &device, nil
}

func (r *gormStatusRepository) AppendStatusLog(entry entities.DeviceStatusLog) error {
	return r.db.Create(&entry).Error
}

func (r *gormStatusRepository) ListStatusLogs(ipAddress string, limit int) ([]entities.DeviceStatusLog, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var logs []entities.DeviceStatusLog
	q := r.db.Model(&entities.DeviceStatusLog{})
	if strings.TrimSpace(ipAddress) != "" {
		q = q.Where("ip_address = ?", strings.TrimSpace(ipAddress))
	}
	err := q.Order("recorded_at DESC").Limit(limit).Find(&logs).Error
	return logs, err
}
