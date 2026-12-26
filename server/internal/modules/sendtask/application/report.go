package application

import (
	"errors"
	"sparkpilot/server/internal/modules/sendtask/domain"
)

type ReportRepository interface {
	QueryRuns(viewer string, admin bool, filter domain.RunFilter) (domain.RunPage, error)
	SummarizeRuns(viewer string, admin bool, filter domain.RunFilter) (domain.RunSummary, error)
}

type TargetQueryRepository interface {
	GetMetadata(viewer string, admin bool, id string) (domain.Run, error)
	QueryTargets(viewer string, admin bool, id, group string, limit, offset int) (domain.TargetPage, error)
}

func (s *Service) GetMetadata(viewer string, admin bool, id string) (domain.Run, error) {
	if repo, ok := s.repository.(TargetQueryRepository); ok {
		run, err := repo.GetMetadata(viewer, admin, id)
		if err != nil {
			return domain.Run{}, ErrRunNotFound
		}
		if admin {
			return publicAdminRun(run), nil
		}
		return publicRun(run), nil
	}
	if admin {
		return s.GetAll(viewer, id)
	}
	return s.Get(viewer, id)
}

func (s *Service) QueryRuns(viewer string, admin bool, filter domain.RunFilter) (domain.RunPage, error) {
	repo, ok := s.repository.(ReportRepository)
	if !ok {
		return domain.RunPage{}, errors.New("run reports unavailable")
	}
	page, err := repo.QueryRuns(viewer, admin, filter)
	if err != nil {
		return page, err
	}
	for i := range page.Runs {
		// Query already excludes target payloads; do not recalculate method counts.
		if admin {
			page.Runs[i] = publicAdminRun(page.Runs[i])
		} else {
			page.Runs[i] = publicRun(page.Runs[i])
		}
	}
	return page, nil
}

func (s *Service) SummarizeRuns(viewer string, admin bool, filter domain.RunFilter) (domain.RunSummary, error) {
	repo, ok := s.repository.(ReportRepository)
	if !ok {
		return domain.RunSummary{}, errors.New("run reports unavailable")
	}
	return repo.SummarizeRuns(viewer, admin, filter)
}

func (s *Service) Targets(viewer string, admin bool, id, group string, limit, offset int) (domain.TargetPage, error) {
	if repo, ok := s.repository.(TargetQueryRepository); ok {
		page, err := repo.QueryTargets(viewer, admin, id, group, limit, offset)
		if err != nil {
			return domain.TargetPage{}, ErrRunNotFound
		}
		for i := range page.Targets {
			sanitizePublicTarget(&page.Targets[i])
		}
		return page, nil
	}
	var run domain.Run
	var err error
	if admin {
		run, err = s.GetAll(viewer, id)
	} else {
		run, err = s.Get(viewer, id)
	}
	if err != nil {
		return domain.TargetPage{}, err
	}
	if !admin && run.Mode == "dry_run" {
		return domain.TargetPage{}, ErrRunNotFound
	}
	page := domain.TargetPage{Targets: []domain.Target{}, Limit: limit, Offset: offset}
	for _, target := range run.Targets {
		if group != "" && domain.TargetGroup(target) != group {
			continue
		}
		if page.Total >= offset && len(page.Targets) < limit {
			page.Targets = append(page.Targets, target)
		}
		page.Total++
	}
	return page, nil
}
