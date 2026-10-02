package application

import (
	"sparkpilot/server/internal/modules/sendtask/domain"
	"time"
)

// stopWhenManagementEnded is called only between targets. Therefore an
// account cancellation, unbind or ownership transfer lets the current target
// reach a definitive result and prevents every remaining target from starting.
func (s *Service) stopWhenManagementEnded(run *domain.Run, processingStarted time.Time) bool {
	active, err := s.credentials.AccountActive(run.OwnerID, run.DouyinUID)
	if err == nil && active {
		return false
	}
	now := time.Now().UTC()
	for index := range run.Targets {
		target := &run.Targets[index]
		if target.Status.Terminal() {
			continue
		}
		target.Status = domain.TargetAccountCancelled
		target.FailedAt, target.UpdatedAt = &now, now
		finishTargetTiming(target)
	}
	run.Errors = append(run.Errors, domain.ErrorRecord{
		Code: "account_management_ended", Phase: domain.PhaseCleanup,
		Message:    "平台账号或抖音号的当前管理关系已结束，当前对象处理完成后停止其余目标",
		OccurredAt: now,
	})
	run.Status, run.FinishedAt = domain.RunAborted, &now
	finishRunTiming(run, &processingStarted)
	markProgress(run, domain.PhaseCleanup, nil)
	s.updateCounts(run)
	s.publish(*run)
	return true
}
