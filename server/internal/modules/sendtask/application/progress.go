package application

import (
	"context"
	"log"
	automationdomain "sparkpilot/server/internal/modules/automation/domain"
	"sparkpilot/server/internal/modules/sendtask/domain"
	"time"
)

func (s *Service) addRunError(run *domain.Run, browser Browser, code string, phase domain.Phase, message string, retryable bool, details map[string]any) {
	record := s.errorRecord(run.OwnerID, browser, code, phase, message, retryable, details)
	run.Errors = append(run.Errors, record)
}

func (s *Service) addTargetError(run *domain.Run, target *domain.Target, browser Browser, code string, phase domain.Phase, message string, retryable bool, details map[string]any) {
	record := s.errorRecord(run.OwnerID, browser, code, phase, message, retryable, details)
	target.Errors = append(target.Errors, record)
	target.UpdatedAt = record.OccurredAt
	if target.Status.Terminal() && target.Status != domain.TargetDryRunVerified && target.Status != domain.TargetSent {
		failedAt := record.OccurredAt
		target.FailedAt = &failedAt
	}
	s.publishWithCounts(run)
}

func (s *Service) captureScreenshot(ownerID string, browser Browser) string {
	if browser == nil || s.screenshots == nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	image, err := browser.Screenshot(ctx)
	if err != nil {
		log.Printf("capture screenshot failed: %v", err)
		return ""
	}
	id, saveErr := s.screenshots.Save(ownerID, image)
	if saveErr != nil {
		log.Printf("save screenshot failed: %v", saveErr)
		return ""
	}
	return "/api/v1/error-screenshots/" + id
}

func (s *Service) errorRecord(ownerID string, browser Browser, code string, phase domain.Phase, message string, retryable bool, details map[string]any) domain.ErrorRecord {
	return domain.ErrorRecord{
		Code:          code,
		Message:       message,
		Phase:         phase,
		Retryable:     retryable,
		OccurredAt:    time.Now().UTC(),
		ScreenshotURL: s.captureScreenshot(ownerID, browser),
		Details:       details,
	}
}

func (s *Service) publishWithCounts(run *domain.Run) {
	s.updateCounts(run)
	s.publish(*run)
}

func (s *Service) updateCounts(run *domain.Run) {
	run.VerifiedCount, run.FailedCount, run.UnknownCount, run.PendingCount, run.SkippedDailyLimitCount = 0, 0, 0, 0, 0
	for _, target := range run.Targets {
		switch target.Status {
		case domain.TargetDryRunVerified, domain.TargetSent:
			run.VerifiedCount++
		case domain.TargetSendUnknown:
			run.UnknownCount++
		case domain.TargetSkippedDailyLimit:
			run.SkippedDailyLimitCount++
		case domain.TargetPending, domain.TargetLocating, domain.TargetOpened, domain.TargetRetryPending, domain.TargetSending:
			run.PendingCount++
		default:
			run.FailedCount++
		}
	}
}

func (s *Service) finishAborted(run *domain.Run) {
	now := time.Now().UTC()
	run.FinishedAt = &now
	finishRunTiming(run, nil)
	run.Status = domain.RunAborted
	s.publishWithCounts(run)
}

func maximumSelectedSnapshotIndex(targets []domain.Target) int {
	maximum := -1
	for _, target := range targets {
		if target.Status.Terminal() || target.SnapshotIndex < 0 {
			continue
		}
		if target.SnapshotIndex > maximum {
			maximum = target.SnapshotIndex
		}
	}
	return maximum
}

func indexOf(ids []string, target string) int {
	for index, id := range ids {
		if id == target {
			return index
		}
	}
	return -1
}

func hasConversation(items []automationdomain.Conversation, id string) bool {
	_, ok := findConversation(items, id)
	return ok
}

func findConversation(items []automationdomain.Conversation, id string) (automationdomain.Conversation, bool) {
	for _, item := range items {
		if item.ID == id {
			return item, true
		}
	}
	return automationdomain.Conversation{}, false
}

func (s *Service) applyPinnedChanges(run *domain.Run, state automationdomain.PageState, snapshotIDs map[string]struct{}, ignored map[string]struct{}, browser Browser) {
	current := make(map[string]struct{})
	for _, conversation := range state.Conversations {
		if conversation.Pinned {
			current[conversation.ID] = struct{}{}
			if _, existed := snapshotIDs[conversation.ID]; !existed {
				ignored[conversation.ID] = struct{}{}
			}
		}
	}
	run.IgnoredAddedPinnedCount = len(ignored)
	for index := range run.Targets {
		target := &run.Targets[index]
		if target.Status.Terminal() {
			continue
		}
		if _, stillPinned := current[target.ConversationID]; !stillPinned {
			target.Status = domain.TargetUnpinned
			s.addTargetError(run, target, browser, "target_unpinned", domain.PhaseVerify, "快照目标在运行期间取消置顶", false, nil)
		}
	}
}
