package auditlog

import "skripsi-be/internal/models/entities"

type ServiceInterface interface {
	List(filter FilterParams) (ListResult, error)
	GetByID(id string) (entities.AuditLog, error)
}

type Service struct {
	repo RepositoryInterface
}

func NewService(repo RepositoryInterface) *Service {
	return &Service{repo: repo}
}

func (s *Service) List(filter FilterParams) (ListResult, error) {
	return s.repo.List(filter)
}

func (s *Service) GetByID(id string) (entities.AuditLog, error) {
	return s.repo.GetByID(id)
}
