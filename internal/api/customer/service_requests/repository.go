package servicerequests

import (
	"errors"
	"skripsi-be/internal/models/entities"

	"gorm.io/gorm"
)

type ServiceRequestRepositoryInterface interface {
	Customer(customerID string) (*entities.Customer, error)
	Product(productID string) (*entities.Products, error)
	Products() ([]entities.Products, error)
	CreateRequest(request *entities.CustomerServiceRequest) error
	ListByCustomer(customerID string) ([]entities.CustomerServiceRequest, error)
	LatestByCustomer(customerID string) (*entities.CustomerServiceRequest, error)
	ByID(id string) (*entities.CustomerServiceRequest, error)
	SaveRequest(request *entities.CustomerServiceRequest) error
	ListPending() ([]entities.CustomerServiceRequest, error)
	ListByStatus(status string) ([]entities.CustomerServiceRequest, error)
}

type ServiceRequestRepositoryStruct struct {
	db *gorm.DB
}

func NewServiceRequestRepository(db *gorm.DB) *ServiceRequestRepositoryStruct {
	return &ServiceRequestRepositoryStruct{db}
}

func (r *ServiceRequestRepositoryStruct) Customer(customerID string) (*entities.Customer, error) {
	customer := &entities.Customer{}
	if err := r.db.Where("id = ?", customerID).First(customer).Error; err != nil {
		return nil, err
	}

	var svc entities.CustomerService
	svcErr := r.db.Preload("Product").
		Where("customer_id = ? AND product_id IS NOT NULL AND product_id <> ''", customerID).
		Order("created_at DESC").
		First(&svc).Error
	if svcErr == nil && svc.ProductID != nil {
		customer.ProductID = *svc.ProductID
		customer.Product = svc.Product
		return customer, nil
	}

	var device entities.NetworkDevice
	err := r.db.Preload("Product").
		Where("customer_id = ? AND product_id IS NOT NULL AND product_id <> ''", customerID).
		Order("created_at DESC").
		First(&device).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	if device.ProductID != nil {
		customer.ProductID = *device.ProductID
		customer.Product = device.Product
	}

	return customer, nil
}

func (r *ServiceRequestRepositoryStruct) Product(productID string) (*entities.Products, error) {
	product := &entities.Products{}
	if err := r.db.Where("id = ?", productID).First(product).Error; err != nil {
		return nil, err
	}
	return product, nil
}

func (r *ServiceRequestRepositoryStruct) Products() ([]entities.Products, error) {
	products := []entities.Products{}
	err := r.db.Order("price ASC").Find(&products).Error
	return products, err
}

func (r *ServiceRequestRepositoryStruct) CreateRequest(request *entities.CustomerServiceRequest) error {
	return r.db.Create(request).Error
}

func (r *ServiceRequestRepositoryStruct) ListByCustomer(customerID string) ([]entities.CustomerServiceRequest, error) {
	requests := []entities.CustomerServiceRequest{}
	err := r.db.
		Where("customer_id = ?", customerID).
		Order("created_at DESC").
		Find(&requests).Error
	return requests, err
}

// LatestByCustomer returns the newest request, used to block duplicate pending
// submissions for the same request type.
func (r *ServiceRequestRepositoryStruct) LatestByCustomer(customerID string) (*entities.CustomerServiceRequest, error) {
	request := &entities.CustomerServiceRequest{}
	err := r.db.
		Where("customer_id = ?", customerID).
		Order("created_at DESC").
		First(request).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return request, nil
}

func (r *ServiceRequestRepositoryStruct) ByID(id string) (*entities.CustomerServiceRequest, error) {
	request := &entities.CustomerServiceRequest{}
	if err := r.db.Where("id = ?", id).First(request).Error; err != nil {
		return nil, err
	}
	return request, nil
}

func (r *ServiceRequestRepositoryStruct) SaveRequest(request *entities.CustomerServiceRequest) error {
	return r.db.Save(request).Error
}

// ListPending powers the admin approval queue.
func (r *ServiceRequestRepositoryStruct) ListPending() ([]entities.CustomerServiceRequest, error) {
	return r.ListByStatus(string(entities.ServiceRequestPending))
}

func (r *ServiceRequestRepositoryStruct) ListByStatus(status string) ([]entities.CustomerServiceRequest, error) {
	requests := []entities.CustomerServiceRequest{}
	q := r.db.Model(&entities.CustomerServiceRequest{})
	switch status {
	case "", "all":
		q = q.Order("created_at DESC")
	case string(entities.ServiceRequestPending):
		q = q.Where("status = ?", status).Order("created_at ASC")
	default:
		q = q.Where("status = ?", status).Order("created_at DESC")
	}
	err := q.Find(&requests).Error
	return requests, err
}
