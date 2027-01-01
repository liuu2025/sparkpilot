package application

import (
	"context"
	"sort"
	automationapp "sparkpilot/server/internal/modules/automation/application"
	automationdomain "sparkpilot/server/internal/modules/automation/domain"
	"sparkpilot/server/internal/modules/sendtask/domain"
	"time"
)

const (
	maxGlobalRecoveryAttempts = 1
	maxIndexRefreshAttempts   = 2
	maxLocateAttempts         = 3
	targetOperationTimeout    = 45 * time.Second
)

var postRunBrowserDrainDelay = 3 * time.Second

func (s *Service) execute(run domain.Run, storageState []byte, request domain.ExecutionRequest) {
	s.coordinator.Lock()
	defer s.coordinator.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	now := time.Now().UTC()
	run.StartedAt = &now
	run.Status = domain.RunInitializing
	markProgress(&run, domain.PhaseInitialization, nil)
	s.publish(run)

	selectedMode := request.TargetMode == domain.TargetModeSelected
	if selectedMode && len(request.SelectedTargets) == 0 {
		s.addRunError(&run, nil, "no_selected_targets", domain.PhaseSnapshot, ErrNoSelectedTargets.Error(), false, nil)
		s.finishAborted(&run)
		return
	}
	selectedIDs := make([]string, 0, len(request.SelectedTargets))
	if selectedMode {
		for _, item := range request.SelectedTargets {
			if item.ConversationID != "" {
				selectedIDs = append(selectedIDs, item.ConversationID)
			}
		}
	}

	syncComplete := false
	var browser Browser
	attemptOpen := func(phase domain.Phase, attempt int) (automationdomain.PageState, bool, bool) {
		if browser != nil {
			browser.Close()
		}
		browser = s.factory()
		openErr := browser.Open(ctx, storageState, run.DouyinUID)
		if openErr == nil {
			onProgress := func(_ automationdomain.PageState) {
				markProgress(&run, domain.PhaseInitialization, nil)
				s.publish(run)
			}
			var state automationdomain.PageState
			var readyErr error
			if selectedMode {
				if waiter, ok := browser.(automationapp.TargetWaiter); ok {
					state, syncComplete, readyErr = waiter.WaitForTargets(ctx, selectedIDs, onProgress)
				} else {
					state, readyErr = browser.WaitReady(ctx)
					syncComplete = readyErr == nil
				}
			} else {
				state, readyErr = browser.WaitReady(ctx)
				syncComplete = readyErr == nil
			}
			if readyErr == nil {
				captureInitializationTiming(&run, browser)
				s.saveInitializationCredential(&run, browser, nil, "")
				return state, true, false
			}
			openErr = readyErr
		}
		code, message, retryable, details := initializationFailure(browser, openErr)
		captureInitializationTiming(&run, browser)
		details["attempt_number"] = attempt
		if run.StartedAt != nil {
			details["task_elapsed_ms"] = time.Since(*run.StartedAt).Milliseconds()
		}
		record := s.errorRecord(run.OwnerID, browser, code, phase, message, retryable, details)
		run.Errors = append(run.Errors, record)
		s.saveInitializationCredential(&run, browser, openErr, record.ScreenshotURL)
		s.publish(run)
		return automationdomain.PageState{}, false, retryable
	}
	open := func(phase domain.Phase, recovery bool) (automationdomain.PageState, bool) {
		if recovery {
			if run.GlobalRecoveryAttempts >= maxGlobalRecoveryAttempts {
				return automationdomain.PageState{}, false
			}
			run.GlobalRecoveryAttempts++
			run.Status = domain.RunRecovering
			s.publish(run)
			state, ok, _ := attemptOpen(phase, run.GlobalRecoveryAttempts+1)
			return state, ok
		}
		state, ok, retryable := attemptOpen(phase, 1)
		if ok || !retryable || run.GlobalRecoveryAttempts >= maxGlobalRecoveryAttempts {
			return state, ok
		}
		run.GlobalRecoveryAttempts++
		run.Status = domain.RunRecovering
		s.publish(run)
		state, ok, _ = attemptOpen(phase, 2)
		return state, ok
	}
	state, ok := open(domain.PhaseInitialization, false)
	if browser != nil {
		defer func() { browser.Close() }()
	}
	if !ok {
		s.finishAborted(&run)
		return
	}
	if state.AccountUID != run.DouyinUID {
		s.addRunError(&run, browser, "account_mismatch", domain.PhaseInitialization, "恢复后的抖音账号与平台绑定账号不一致", false, nil)
		s.finishAborted(&run)
		return
	}

	markProgress(&run, domain.PhaseSnapshot, nil)
	snapshotStarted := time.Now()
	snapshotAt := time.Now().UTC()
	run.Timing.SnapshotConvCount = len(state.Conversations)
	run.Timing.SnapshotSortedCount = len(state.SortedIDs)
	pinnedCount := 0
	for _, conversation := range state.Conversations {
		if conversation.Pinned && (conversation.Type == 1 || conversation.Type == 2) {
			pinnedCount++
		}
	}
	run.Timing.SnapshotPinnedCount = pinnedCount

	if selectedMode {
		liveByID := make(map[string]automationdomain.Conversation, len(state.Conversations))
		for _, conv := range state.Conversations {
			liveByID[conv.ID] = conv
		}
		for _, sel := range request.SelectedTargets {
			if sel.ConversationID == "" {
				continue
			}
			displayName := sel.DisplayName
			shortID := sel.ShortID
			convType := sel.ConversationType
			if live, exists := liveByID[sel.ConversationID]; exists {
				if live.Name != "" {
					displayName = live.Name
				}
				if live.ShortID != "" {
					shortID = live.ShortID
				}
				if live.Type == 1 || live.Type == 2 {
					convType = live.Type
				}
			}
			run.Targets = append(run.Targets, domain.Target{
				ConversationID: sel.ConversationID, ShortID: shortID, ConversationType: convType,
				DisplayName: displayName, SnapshotIndex: indexOf(state.SortedIDs, sel.ConversationID),
				SnapshotCreatedAt: snapshotAt, Status: domain.TargetPending, UpdatedAt: snapshotAt,
			})
		}
	} else {
		for _, conversation := range state.Conversations {
			if !conversation.Pinned || (conversation.Type != 1 && conversation.Type != 2) {
				continue
			}
			run.Targets = append(run.Targets, domain.Target{
				ConversationID: conversation.ID, ShortID: conversation.ShortID, ConversationType: conversation.Type,
				DisplayName: conversation.Name, SnapshotIndex: indexOf(state.SortedIDs, conversation.ID),
				SnapshotCreatedAt: snapshotAt, Status: domain.TargetPending, UpdatedAt: snapshotAt,
			})
		}
		sort.SliceStable(run.Targets, func(i, j int) bool {
			left, right := run.Targets[i].SnapshotIndex, run.Targets[j].SnapshotIndex
			if left < 0 {
				return false
			}
			if right < 0 {
				return true
			}
			return left < right
		})
	}
	run.SnapshotTargetCount = len(run.Targets)
	run.SelectedTargetCount = len(run.Targets)
	limitedProcessing := false
	processingTargetLimit := 0
	if run.Mode == "send" && s.allowances != nil {
		allowance, allowanceErr := s.allowances.ReserveDailyTargets(run.OwnerID, run.DouyinUID, run.ID, len(run.Targets), time.Now())
		if allowanceErr != nil {
			s.addRunError(&run, browser, "daily_target_quota_failed", domain.PhaseSnapshot, "无法预占今日发送额度", true, map[string]any{"reason": allowanceErr.Error()})
			s.finishAborted(&run)
			return
		}
		run.SelectedTargetCount = allowance.Selected
		limitedProcessing = !allowance.Unlimited
		processingTargetLimit = allowance.Limit
		run.DailyTargetsUsedBefore = allowance.UsedBefore
		run.DailyTargetsUsedAfter = allowance.UsedAfter
		if !allowance.Unlimited {
			limit := allowance.Limit
			run.DailyTargetLimit = &limit
		}
		for index := allowance.Selected; index < len(run.Targets); index++ {
			run.Targets[index].Status = domain.TargetSkippedDailyLimit
			run.Targets[index].UpdatedAt = time.Now().UTC()
		}
		run.SkippedDailyLimitCount = len(run.Targets) - allowance.Selected
		if allowance.Selected == 0 && len(run.Targets) > 0 {
			run.LimitMessage = "今日发送额度已用完"
		}
	}
	run.Timing.SnapshotElapsedMS = time.Since(snapshotStarted).Milliseconds()
	run.PendingCount = run.SelectedTargetCount
	snapshotIDs := make(map[string]struct{}, len(run.Targets))
	targetIndex := make(map[string]int, len(run.Targets))
	for index := range run.Targets {
		snapshotIDs[run.Targets[index].ConversationID] = struct{}{}
		targetIndex[run.Targets[index].ConversationID] = index
	}
	ignoredAdded := make(map[string]struct{})
	s.publish(run)
	processingCtx, processingCancel, processingStarted := s.beginProcessingContext(ctx, &run, limitedProcessing, processingTargetLimit)
	defer processingCancel()
	s.publish(run)

	readState := func() (automationdomain.PageState, bool) {
		current, err := browser.State(processingCtx)
		if err == nil {
			return current, true
		}
		s.addRunError(&run, browser, "read_page_state_failed", domain.PhaseRecovery, "读取聊天页状态失败，正在尝试恢复", true, nil)
		run.Status = domain.RunRecovering
		s.publish(run)
		return open(domain.PhaseRecovery, true)
	}

	// Selected snapshot mode skips fast_scan cursor completely and targets each
	// selected conversation directly by conversation_id (direct_open -> scroll_click_fallback).
	if !selectedMode {
		run.Status = domain.RunFastScan
		s.publish(run)
		if s.stopWhenManagementEnded(&run, processingStarted) {
			return
		}
		maxFastScanIndex := maximumSelectedSnapshotIndex(run.Targets)
		for scanIndex := 0; scanIndex <= maxFastScanIndex; scanIndex++ {
			if s.stopWhenManagementEnded(&run, processingStarted) {
				return
			}
			if processingCtx.Err() != nil {
				s.abortProcessingTimeout(&run, browser, processingStarted)
				return
			}
			for refresh := 0; refresh < maxIndexRefreshAttempts; refresh++ {
				current, available := readState()
				if !available {
					s.finishAborted(&run)
					return
				}
				s.applyPinnedChanges(&run, current, snapshotIDs, ignoredAdded, browser)
				if scanIndex >= len(current.SortedIDs) {
					break
				}
				id := current.SortedIDs[scanIndex]
				targetPosition, isTarget := targetIndex[id]
				if !isTarget || run.Targets[targetPosition].Status.Terminal() {
					break
				}
				refreshed, available := readState()
				if !available {
					s.finishAborted(&run)
					return
				}
				if scanIndex >= len(refreshed.SortedIDs) || refreshed.SortedIDs[scanIndex] != id {
					continue
				}
				target := &run.Targets[targetPosition]
				currentTargetIndex := target.SnapshotIndex
				markProgress(&run, domain.PhaseLocate, &currentTargetIndex)
				target.FastScanSeen = true
				target.LocateMethod = "fast_scan"
				s.processTarget(processingCtx, &run, target, browser, scanIndex, false, request, true)
				break
			}
		}
		if processingCtx.Err() != nil {
			s.abortProcessingTimeout(&run, browser, processingStarted)
			return
		}
	}

	run.Status = domain.RunPreciseFallback
	markProgress(&run, domain.PhaseLocate, nil)
	s.publish(run)
	for index := range run.Targets {
		if s.stopWhenManagementEnded(&run, processingStarted) {
			return
		}
		if processingCtx.Err() != nil {
			s.abortProcessingTimeout(&run, browser, processingStarted)
			return
		}
		target := &run.Targets[index]
		if target.Status.Terminal() {
			continue
		}
		located := false
		for attempt := 0; attempt < maxLocateAttempts; attempt++ {
			if s.stopWhenManagementEnded(&run, processingStarted) {
				return
			}
			if processingCtx.Err() != nil {
				s.abortProcessingTimeout(&run, browser, processingStarted)
				return
			}
			current, available := readState()
			if !available {
				s.finishAborted(&run)
				return
			}
			if !selectedMode {
				s.applyPinnedChanges(&run, current, snapshotIDs, ignoredAdded, browser)
				if target.Status.Terminal() {
					break
				}
			}
			latestIndex := indexOf(current.SortedIDs, target.ConversationID)
			if latestIndex < 0 {
				if !hasConversation(current.Conversations, target.ConversationID) {
					if selectedMode && !syncComplete {
						if waiter, ok := browser.(automationapp.TargetWaiter); ok {
							waited, done, waitErr := waiter.WaitForTargets(processingCtx, []string{target.ConversationID}, nil)
							if waitErr == nil {
								current = waited
								syncComplete = syncComplete || done
								latestIndex = indexOf(current.SortedIDs, target.ConversationID)
							}
						}
					}
					if !hasConversation(current.Conversations, target.ConversationID) {
						target.Status = domain.TargetConversationMissing
						s.addTargetError(&run, target, browser, "conversation_missing", domain.PhaseLocate, "会话已不在主会话集合中", false, nil)
						break
					}
				}
				if latestIndex < 0 && !selectedMode {
					time.Sleep(time.Duration(attempt+1) * 250 * time.Millisecond)
					continue
				}
			}
			if !selectedMode {
				target.LocateMethod = "precise_fallback"
			}
			currentTargetIndex := target.SnapshotIndex
			markProgress(&run, domain.PhaseLocate, &currentTargetIndex)
			if s.processTarget(processingCtx, &run, target, browser, latestIndex, attempt == maxLocateAttempts-1, request, !selectedMode) {
				located = true
				break
			}
			time.Sleep(time.Duration(attempt+1) * 250 * time.Millisecond)
		}
		if !located && !target.Status.Terminal() {
			target.Status = domain.TargetLocateFailed
			target.UpdatedAt = time.Now().UTC()
		}
		s.publishWithCounts(&run)
	}

	finished := time.Now().UTC()
	run.FinishedAt = &finished
	finishRunTiming(&run, &processingStarted)
	markProgress(&run, domain.PhaseCleanup, nil)
	s.updateCounts(&run)
	if run.Mode == "send" && (run.VerifiedCount > 0 || run.UnknownCount > 0) {
		waitContextDuration(ctx, postRunBrowserDrainDelay)
	}
	if run.FailedCount > 0 || run.UnknownCount > 0 || len(run.Errors) > 0 {
		run.Status = domain.RunCompletedWithErrors
	} else {
		run.Status = domain.RunCompleted
	}
	s.publish(run)
}
