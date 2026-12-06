package auditlog

import (
	"math"
	"strings"
	"time"

	"skripsi-be/internal/models/entities"

	"gorm.io/gorm"
)

type FilterParams struct {
	Entity   string
	UserID   string
	Action   string
	RecordID string
	DateFrom string
	DateTo   string
	Search   string
	Page     int
	Limit    int
}

type ListResult struct {
	Items      []entities.AuditLog `json:"items"`
	Total      int64               `json:"total"`
	Page       int                 `json:"page"`
	Limit      int                 `json:"limit"`
	TotalPages int                 `json:"total_pages"`
}

type RepositoryInterface interface {
	List(filter FilterParams) (ListResult, error)
	GetByID(id string) (entities.AuditLog, error)
}

type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) List(filter FilterParams) (ListResult, error) {
	page := filter.Page
	if page < 1 {
		page = 1
	}
	limit := filter.Limit
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	query := r.db.Model(&entities.AuditLog{})

	if v := strings.TrimSpace(filter.Entity); v != "" {
		query = query.Where("entity = ?", strings.ToLower(v))
	}
	if v := strings.TrimSpace(filter.UserID); v != "" {
		query = query.Where("user_id = ?", v)
	}
	if v := strings.TrimSpace(filter.Action); v != "" {
		query = query.Where("action = ?", strings.ToLower(v))
	}
	if v := strings.TrimSpace(filter.RecordID); v != "" {
		query = query.Where("record_id = ?", v)
	}
	if v := strings.TrimSpace(filter.DateFrom); v != "" {
		if parsed, err := time.Parse("2006-01-02", v); err == nil {
			query = query.Where("created_at >= ?", parsed)
		}
	}
	if v := strings.TrimSpace(filter.DateTo); v != "" {
		if parsed, err := time.Parse("2006-01-02", v); err == nil {
			endOfDay := parsed.Add(24*time.Hour - time.Nanosecond)
			query = query.Where("created_at <= ?", endOfDay)
		}
	}
	if v := strings.TrimSpace(filter.Search); v != "" {
		like := "%" + v + "%"
		query = query.Where("actor_name LIKE ? OR record_id LIKE ? OR entity LIKE ? OR old_value LIKE ? OR new_value LIKE ?",
			like, like, like, like, like)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return ListResult{}, err
	}

	var items []entities.AuditLog
	offset := (page - 1) * limit
	if err := query.Preload("User", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "name", "email")
	}).Order("created_at DESC").Offset(offset).Limit(limit).Find(&items).Error; err != nil {
		return ListResult{}, err
	}

	totalPages := 1
	if total > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(limit)))
	}

	return ListResult{
		Items:      items,
		Total:      total,
		Page:       page,
		Limit:      limit,
		TotalPages: totalPages,
	}, nil
}

func (r *Repository) GetByID(id string) (entities.AuditLog, error) {
	var item entities.AuditLog
	err := r.db.Preload("User", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "name", "email")
	}).First(&item, "id = ?", id).Error
	return item, err
}
