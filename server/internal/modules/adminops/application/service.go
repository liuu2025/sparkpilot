package application

import "sparkpilot/server/internal/modules/adminops/domain"

type Repository interface {
	List(adminID string, filter domain.AuditFilter) (domain.AuditPage, error)
}

type Service struct{ repository Repository }

func New(repository Repository) *Service { return &Service{repository: repository} }

func (s *Service) List(adminID string, filter domain.AuditFilter) (domain.AuditPage, error) {
	if filter.Limit < 1 || filter.Limit > 100 {
		filter.Limit = 20
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	return s.repository.List(adminID, filter)
}
