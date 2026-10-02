package application

import (
	"context"
	automationapp "sparkpilot/server/internal/modules/automation/application"
	"sparkpilot/server/internal/modules/sendtask/domain"
	"time"
)

const (
	ordinaryProcessingTimeout = 10 * time.Minute
)

func ordinaryProcessingLimit(_ int) time.Duration {
	return ordinaryProcessingTimeout
}

func markProgress(run *domain.Run, phase domain.Phase, targetIndex *int) {
	now := time.Now().UTC()
	run.CurrentPhase = phase
	run.CurrentTargetIndex = targetIndex
	run.LastProgressAt = &now
}

func captureInitializationTiming(run *domain.Run, browser Browser) {
	if provider, ok := browser.(automationapp.InitializationDiagnosticsProvider); ok {
		details := provider.InitializationDiagnostics()
		run.Timing.BrowserLaunchElapsedMS = diagnosticMilliseconds(details, "browser_launch_elapsed_ms")
		run.Timing.PageReadyElapsedMS = diagnosticMilliseconds(details, "page_ready_elapsed_ms")
	}
	if run.StartedAt != nil {
		run.Timing.InitializationElapsedMS = time.Since(*run.StartedAt).Milliseconds()
	}
}

func diagnosticMilliseconds(values map[string]any, key string) int64 {
	switch value := values[key].(type) {
	case int64:
		return value
	case int:
		return int64(value)
	case float64:
		return int64(value)
	default:
		return 0
	}
}

func (s *Service) beginProcessingContext(parent context.Context, run *domain.Run, limited bool, limit int) (context.Context, context.CancelFunc, time.Time) {
	started := time.Now().UTC()
	markProgress(run, domain.PhaseLocate, nil)
	if !limited {
		return parent, func() {}, started
	}
	timeout := s.processingLimit(limit)
	if s := timeout; s > 0 {
		run.Timing.ProcessingTimeoutMS = s.Milliseconds()
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	return ctx, cancel, started
}

func finishRunTiming(run *domain.Run, processingStarted *time.Time) {
	now := time.Now().UTC()
	if processingStarted != nil {
		run.Timing.ProcessingElapsedMS = now.Sub(*processingStarted).Milliseconds()
	}
	if run.StartedAt != nil {
		run.Timing.TotalElapsedMS = now.Sub(*run.StartedAt).Milliseconds()
	}
}

func finishTargetTiming(target *domain.Target) {
	if target.Timing.FirstAttemptAt != nil {
		target.Timing.TotalElapsedMS = time.Since(*target.Timing.FirstAttemptAt).Milliseconds()
	}
}

func (s *Service) abortProcessingTimeout(run *domain.Run, browser Browser, processingStarted time.Time) {
	now := time.Now().UTC()
	for index := range run.Targets {
		target := &run.Targets[index]
		if target.Status.Terminal() {
			continue
		}
		if target.Status == domain.TargetSending {
			target.Status = domain.TargetSendUnknown
		} else {
			target.Status = domain.TargetTaskTimeout
		}
		target.UpdatedAt = now
		failedAt := now
		target.FailedAt = &failedAt
		finishTargetTiming(target)
	}
	run.Timing.ProcessingElapsedMS = now.Sub(processingStarted).Milliseconds()
	markProgress(run, domain.PhaseCleanup, nil)
	s.addRunError(run, browser, "processing_timeout", domain.PhaseCleanup,
		"普通套餐发送阶段达到安全时间上限，已停止剩余目标", false,
		map[string]any{"processing_timeout_ms": run.Timing.ProcessingTimeoutMS})
	s.finishAborted(run)
}
