package application

import (
	"context"
	"errors"
	automationapp "sparkpilot/server/internal/modules/automation/application"
	"sparkpilot/server/internal/modules/sendtask/domain"
	"strings"
	"time"
)

type resolvedTargetContent struct {
	kind       string // "text" | "emoji"
	text       string
	timeFormat string
	emojiName  string
	summary    string
}

func resolveTargetContent(request domain.ExecutionRequest, targetID string, requirePinned bool) resolvedTargetContent {
	if !requirePinned {
		for _, sel := range request.SelectedTargets {
			if sel.ConversationID != targetID {
				continue
			}
			switch sel.ContentMode {
			case domain.ContentModeText:
				tf := sel.MessageTimeFormat
				if tf == "" {
					tf = "none"
				}
				return resolvedTargetContent{
					kind:       "text",
					text:       sel.MessageText,
					timeFormat: tf,
					summary:    summarizeTextContent(sel.MessageText),
				}
			case domain.ContentModeEmoji:
				name := strings.TrimSpace(sel.EmojiName)
				return resolvedTargetContent{
					kind:      "emoji",
					emojiName: name,
					summary:   name,
				}
			}
			break
		}
	}
	if request.DefaultContentType == domain.ContentModeEmoji {
		name := strings.TrimSpace(request.DefaultEmojiName)
		return resolvedTargetContent{
			kind:      "emoji",
			emojiName: name,
			summary:   name,
		}
	}
	tf := request.MessageTimeFormat
	if tf == "" {
		if request.IncludeRealTime {
			tf = "full"
		} else {
			tf = "none"
		}
	}
	return resolvedTargetContent{
		kind:       "text",
		text:       request.MessageText,
		timeFormat: tf,
		summary:    summarizeTextContent(request.MessageText),
	}
}

func summarizeTextContent(text string) string {
	trimmed := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(text, "\r", " "), "\n", " "))
	runes := []rune(trimmed)
	if len(runes) > 24 {
		return string(runes[:24]) + "…"
	}
	return trimmed
}

var (
	postSendScreenshotDelay = 350 * time.Millisecond
	postSendTargetInterval  = 1 * time.Second
)

func waitForPostSendPaint(ctx context.Context) {
	waitContextDuration(ctx, postSendScreenshotDelay)
}

func waitBetweenSendTargets(ctx context.Context) {
	waitContextDuration(ctx, postSendTargetInterval)
}

func waitContextDuration(ctx context.Context, d time.Duration) {
	if d <= 0 {
		return
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}

func hasRemainingTargets(targets []domain.Target) bool {
	for _, item := range targets {
		if !item.Status.Terminal() {
			return true
		}
	}
	return false
}

func openTargetConversation(ctx context.Context, browser Browser, target *domain.Target, latestIndex int) error {
	if opener, ok := browser.(automationapp.DirectOpener); ok {
		if err := opener.DirectOpen(ctx, target.ConversationID); err == nil {
			target.LocateMethod = "direct_open"
			return nil
		}
	}
	if latestIndex < 0 {
		return errors.New("target conversation is not in sorted list")
	}
	err := browser.LocateAndOpen(ctx, target.ConversationID, latestIndex)
	if err == nil && (target.LocateMethod == "" || target.LocateMethod == "direct_open") {
		target.LocateMethod = "scroll_click_fallback"
	}
	return err
}

func (s *Service) processTarget(ctx context.Context, run *domain.Run, target *domain.Target, browser Browser, latestIndex int, finalAttempt bool, request domain.ExecutionRequest, requirePinned bool) bool {
	if target.Status.Terminal() {
		return false
	}
	targetContext, cancel := context.WithTimeout(ctx, targetOperationTimeout)
	defer cancel()
	ctx = targetContext
	if target.Timing.FirstAttemptAt == nil {
		started := time.Now().UTC()
		target.Timing.FirstAttemptAt = &started
	}
	currentTargetIndex := target.SnapshotIndex
	markProgress(run, domain.PhaseLocate, &currentTargetIndex)
	target.Status = domain.TargetLocating
	target.LocateAttempts++
	target.UpdatedAt = time.Now().UTC()
	s.publishWithCounts(run)
	locateStarted := time.Now()
	if err := openTargetConversation(ctx, browser, target, latestIndex); err != nil {
		target.Timing.LocateElapsedMS += time.Since(locateStarted).Milliseconds()
		code, message := "locate_failed", "无法安全定位当前渲染会话行"
		if errors.Is(err, context.DeadlineExceeded) {
			code, message = "locate_timeout", "定位并打开会话超过单目标时间限制"
			target.Status = domain.TargetLocateTimeout
		} else if errors.Is(err, automationapp.ErrRowIdentityUnavailable) {
			code = "row_identity_unverified"
			message = "当前页面无法在点击前确认渲染行的会话 ID，已禁止点击"
		}
		if target.Status == domain.TargetLocateTimeout {
			// A stage timeout is terminal for this target so the next target can continue.
		} else if finalAttempt {
			target.Status = domain.TargetLocateFailed
		} else {
			target.Status = domain.TargetRetryPending
		}
		if target.Status.Terminal() {
			finishTargetTiming(target)
		}
		s.addTargetError(run, target, browser, code, domain.PhaseLocate, message, !finalAttempt, map[string]any{"attempt": target.LocateAttempts})
		return false
	}
	target.Timing.LocateElapsedMS += time.Since(locateStarted).Milliseconds()
	markProgress(run, domain.PhaseVerify, &currentTargetIndex)
	verifyStarted := time.Now()
	current, err := browser.State(ctx)
	if err != nil {
		target.Timing.VerifyElapsedMS += time.Since(verifyStarted).Milliseconds()
		target.Status = domain.TargetRetryPending
		s.addTargetError(run, target, browser, "post_open_state_failed", domain.PhaseOpen, "打开会话后无法读取当前状态", true, nil)
		return false
	}
	if current.CurrentID != target.ConversationID {
		target.Timing.VerifyElapsedMS += time.Since(verifyStarted).Milliseconds()
		target.Status = domain.TargetConversationMismatch
		finishTargetTiming(target)
		s.addTargetError(run, target, browser, "conversation_mismatch", domain.PhaseVerify, "当前聊天窗口与目标会话不一致，已禁止继续", false, nil)
		return false
	}
	conversation, exists := findConversation(current.Conversations, target.ConversationID)
	if !exists {
		target.Timing.VerifyElapsedMS += time.Since(verifyStarted).Milliseconds()
		target.Status = domain.TargetConversationMissing
		finishTargetTiming(target)
		s.addTargetError(run, target, browser, "conversation_missing", domain.PhaseVerify, "目标会话已不在当前会话集合中", false, nil)
		return false
	}
	if requirePinned && !conversation.Pinned {
		target.Timing.VerifyElapsedMS += time.Since(verifyStarted).Milliseconds()
		target.Status = domain.TargetUnpinned
		finishTargetTiming(target)
		s.addTargetError(run, target, browser, "target_unpinned", domain.PhaseVerify, "目标在发送前已取消置顶", false, nil)
		return false
	}
	if conversation.Name != "" {
		if conversation.Name != target.DisplayName {
			if updater, ok := s.snapshots.(SnapshotDisplayNameUpdater); ok {
				_ = updater.UpdateDisplayName(run.BindingID, target.ConversationID, conversation.Name, time.Now().UTC())
			}
		}
		target.DisplayName = conversation.Name
	}
	target.Timing.VerifyElapsedMS += time.Since(verifyStarted).Milliseconds()
	resolved := resolveTargetContent(request, target.ConversationID, requirePinned)
	target.ContentKind = resolved.kind
	target.ContentSummary = resolved.summary
	if run.Mode == "dry_run" {
		target.Status = domain.TargetDryRunVerified
		target.UpdatedAt = time.Now().UTC()
		finishTargetTiming(target)
		s.publishWithCounts(run)
		return true
	}
	if s.allowances == nil {
		target.Status = domain.TargetSendFailed
		s.addTargetError(run, target, browser, "send_intent_failed", domain.PhaseSend, "发送额度服务不可用，未执行发送", false, nil)
		return true
	}
	if resolved.kind == "emoji" {
		if strings.TrimSpace(resolved.emojiName) == "" {
			target.Status = domain.TargetSendFailed
			finishTargetTiming(target)
			s.addTargetError(run, target, browser, "emoji_not_found", domain.PhaseInput, "未配置要发送的官方表情，请重选", false, nil)
			return true
		}
		if s.emojis != nil {
			usable, reason, checkErr := s.emojis.CheckUsable(resolved.emojiName)
			if checkErr != nil {
				target.Status = domain.TargetSendFailed
				finishTargetTiming(target)
				s.addTargetError(run, target, browser, "emoji_check_failed", domain.PhaseVerify, "无法校验官方表情可用状态，未执行发送", false, map[string]any{"reason": checkErr.Error()})
				return true
			}
			if !usable {
				code := reason
				msg := "该表情已下架或不可用，请重选"
				if reason == "emoji_disabled" {
					msg = "该表情已停用，请重选"
				} else if reason == "emoji_not_found" {
					msg = "未找到该官方表情，请重选"
				}
				target.Status = domain.TargetSendFailed
				finishTargetTiming(target)
				s.addTargetError(run, target, browser, code, domain.PhaseVerify, msg, false, map[string]any{"emoji_name": resolved.emojiName})
				return true
			}
		}
		emojiSender, ok := browser.(automationapp.EmojiSender)
		if !ok {
			target.Status = domain.TargetSendFailed
			finishTargetTiming(target)
			s.addTargetError(run, target, browser, "emoji_sender_unavailable", domain.PhaseSend, "当前浏览器驱动不支持发送官方表情", false, nil)
			return true
		}
		if err := s.allowances.BeginTargetSend(run.ID, target.ConversationID, time.Now()); err != nil {
			target.Status = domain.TargetSendFailed
			s.addTargetError(run, target, browser, "send_intent_failed", domain.PhaseSend, "无法保存发送记录，未执行发送", false, map[string]any{"reason": err.Error()})
			return true
		}
		target.Status = domain.TargetSending
		target.SendAttempts++
		attemptedAt := time.Now().UTC()
		target.AttemptedAt = &attemptedAt
		target.UpdatedAt = attemptedAt
		markProgress(run, domain.PhaseSend, &currentTargetIndex)
		s.publishWithCounts(run)
		sendStarted := time.Now()
		var sendErr error
		if !requirePinned {
			sendErr = emojiSender.SendEmojiUnpinned(ctx, target.ConversationID, resolved.emojiName)
		} else {
			sendErr = emojiSender.SendEmoji(ctx, target.ConversationID, resolved.emojiName)
		}
		if sendErr != nil {
			target.Timing.SendElapsedMS += time.Since(sendStarted).Milliseconds()
			outcome := "not_sent"
			if errors.Is(sendErr, automationapp.ErrSendUnknown) || errors.Is(sendErr, automationapp.ErrEmojiMismatch) {
				outcome = "unknown"
			}
			outcomeErr := s.allowances.FinishTargetSend(run.ID, target.ConversationID, outcome, time.Now())
			if outcomeErr != nil {
				target.Status = domain.TargetSendUnknown
				s.addTargetError(run, target, browser, "send_outcome_save_failed", domain.PhaseConfirm, "发送结果未能保存，暂按结果未知保留额度", false, nil)
			} else if errors.Is(sendErr, automationapp.ErrEmojiNotFound) {
				target.Status = domain.TargetSendFailed
				s.addTargetError(run, target, browser, "emoji_not_found", domain.PhaseSend, "抖音表情面板中未找到「"+resolved.emojiName+"」，未发送", false, map[string]any{"emoji_name": resolved.emojiName})
			} else if errors.Is(sendErr, automationapp.ErrEmojiAmbiguous) {
				target.Status = domain.TargetSendFailed
				s.addTargetError(run, target, browser, "emoji_ambiguous", domain.PhaseSend, "抖音表情面板存在多个同名表情「"+resolved.emojiName+"」，已禁止发送以防发错", false, map[string]any{"emoji_name": resolved.emojiName})
			} else if errors.Is(sendErr, automationapp.ErrEmojiButtonMissing) || errors.Is(sendErr, automationapp.ErrEmojiPanelTimeout) {
				target.Status = domain.TargetSendFailed
				s.addTargetError(run, target, browser, "emoji_panel_failed", domain.PhaseSend, "无法打开抖音官方表情面板，未发送", false, map[string]any{"emoji_name": resolved.emojiName, "reason": sendErr.Error()})
			} else if errors.Is(sendErr, automationapp.ErrConversationChanged) {
				target.Status = domain.TargetConversationMismatch
				s.addTargetError(run, target, browser, "conversation_mismatch_before_send", domain.PhaseVerify, "打开表情面板后当前会话发生变化，已禁止发送", false, nil)
			} else if errors.Is(sendErr, automationapp.ErrTargetUnpinned) {
				target.Status = domain.TargetUnpinned
				s.addTargetError(run, target, browser, "target_unpinned_before_send", domain.PhaseVerify, "打开表情面板后目标已取消置顶，已禁止发送", false, nil)
			} else if errors.Is(sendErr, automationapp.ErrEmojiMismatch) {
				target.Status = domain.TargetSendUnknown
				details := map[string]any{"emoji_name": resolved.emojiName}
				var mmErr *automationapp.EmojiMismatchError
				if errors.As(sendErr, &mmErr) {
					details["actual_type"] = mmErr.ActualType
					details["actual_name"] = mmErr.ActualName
					for k, v := range mmErr.Details {
						details[k] = v
					}
				}
				s.addTargetError(run, target, browser, "emoji_mismatch", domain.PhaseConfirm, "发送后确认的表情与目标不一致，请查看截图核对", false, details)
			} else if errors.Is(sendErr, automationapp.ErrSendUnknown) {
				target.Status = domain.TargetSendUnknown
				var details map[string]any
				var unknownErr *automationapp.SendUnknownError
				if errors.As(sendErr, &unknownErr) && len(unknownErr.Details) > 0 {
					details = unknownErr.Details
				}
				s.addTargetError(run, target, browser, "send_unknown", domain.PhaseConfirm, "表情已点击发送，但无法确认服务端是否接收；为避免重复发送，本轮不重试", false, details)
			} else {
				target.Status = domain.TargetSendFailed
				s.addTargetError(run, target, browser, "send_failed", domain.PhaseSend, "官方表情发送失败", false, map[string]any{"emoji_name": resolved.emojiName, "reason": sendErr.Error()})
			}
			finishTargetTiming(target)
			s.publishWithCounts(run)
			if target.Status == domain.TargetSendUnknown && run.Mode == "send" && hasRemainingTargets(run.Targets) {
				waitBetweenSendTargets(ctx)
			}
			return true
		}
		target.Timing.SendElapsedMS += time.Since(sendStarted).Milliseconds()
		if err := s.allowances.FinishTargetSend(run.ID, target.ConversationID, "sent", time.Now()); err != nil {
			target.Status = domain.TargetSendUnknown
			finishTargetTiming(target)
			s.addTargetError(run, target, browser, "send_outcome_save_failed", domain.PhaseConfirm, "发送结果未能保存，暂按结果未知保留额度", false, nil)
			if run.Mode == "send" && hasRemainingTargets(run.Targets) {
				waitBetweenSendTargets(ctx)
			}
			return true
		}
		waitForPostSendPaint(ctx)
		target.ScreenshotURL = s.captureScreenshot(run.OwnerID, browser)
		target.Status = domain.TargetSent
		sentAt := time.Now().UTC()
		target.SentAt = &sentAt
		target.UpdatedAt = sentAt
		finishTargetTiming(target)
		s.publishWithCounts(run)
		if run.Mode == "send" && hasRemainingTargets(run.Targets) {
			waitBetweenSendTargets(ctx)
		}
		return true
	}

	message := resolved.text
	timeFormat := resolved.timeFormat
	if strings.TrimSpace(message) == "" {
		target.Status = domain.TargetSendFailed
		finishTargetTiming(target)
		s.addTargetError(run, target, browser, "message_empty", domain.PhaseInput, "发送消息内容为空，未执行发送", false, nil)
		return true
	}
	if timeFormat != "none" {
		location, err := time.LoadLocation(request.Timezone)
		if err != nil {
			target.Status = domain.TargetSendFailed
			finishTargetTiming(target)
			s.addTargetError(run, target, browser, "message_time_zone_invalid", domain.PhaseInput, "无法生成真实发送时间", false, nil)
			return true
		}
		now := time.Now().In(location)
		switch timeFormat {
		case "full":
			message += "\n" + now.Format("2006-01-02 15:04")
		case "compact":
			message += "\n" + now.Format("1月2日 15:04")
		default:
			target.Status = domain.TargetSendFailed
			finishTargetTiming(target)
			s.addTargetError(run, target, browser, "message_time_format_invalid", domain.PhaseInput, "消息时间格式无效", false, nil)
			return true
		}
	}
	if err := s.allowances.BeginTargetSend(run.ID, target.ConversationID, time.Now()); err != nil {
		target.Status = domain.TargetSendFailed
		s.addTargetError(run, target, browser, "send_intent_failed", domain.PhaseSend, "无法保存发送记录，未执行发送", false, map[string]any{"reason": err.Error()})
		return true
	}
	target.Status = domain.TargetSending
	target.SendAttempts++
	attemptedAt := time.Now().UTC()
	target.AttemptedAt = &attemptedAt
	target.UpdatedAt = attemptedAt
	markProgress(run, domain.PhaseSend, &currentTargetIndex)
	s.publishWithCounts(run)
	sendStarted := time.Now()
	var sendErr error
	if !requirePinned {
		if sender, ok := browser.(automationapp.TargetSender); ok {
			sendErr = sender.SendTextUnpinned(ctx, target.ConversationID, message)
		} else {
			sendErr = browser.SendText(ctx, target.ConversationID, message)
		}
	} else {
		sendErr = browser.SendText(ctx, target.ConversationID, message)
	}
	if sendErr != nil {
		target.Timing.SendElapsedMS += time.Since(sendStarted).Milliseconds()
		outcome := "not_sent"
		if errors.Is(sendErr, automationapp.ErrSendUnknown) {
			outcome = "unknown"
		}
		outcomeErr := s.allowances.FinishTargetSend(run.ID, target.ConversationID, outcome, time.Now())
		if outcomeErr != nil {
			target.Status = domain.TargetSendUnknown
			s.addTargetError(run, target, browser, "send_outcome_save_failed", domain.PhaseConfirm, "发送结果未能保存，暂按结果未知保留额度", false, nil)
		} else if errors.Is(sendErr, automationapp.ErrConversationChanged) {
			target.Status = domain.TargetConversationMismatch
			s.addTargetError(run, target, browser, "conversation_mismatch_before_send", domain.PhaseVerify, "输入消息后当前会话发生变化，已清空输入并禁止发送", false, nil)
		} else if errors.Is(sendErr, automationapp.ErrTargetUnpinned) {
			target.Status = domain.TargetUnpinned
			s.addTargetError(run, target, browser, "target_unpinned_before_send", domain.PhaseVerify, "输入消息后目标已取消置顶，已清空输入并禁止发送", false, nil)
		} else if errors.Is(sendErr, automationapp.ErrSendUnknown) {
			target.Status = domain.TargetSendUnknown
			var details map[string]any
			var unknownErr *automationapp.SendUnknownError
			if errors.As(sendErr, &unknownErr) && len(unknownErr.Details) > 0 {
				details = unknownErr.Details
			}
			s.addTargetError(run, target, browser, "send_unknown", domain.PhaseConfirm, "消息已提交，但无法确认服务端是否接收；为避免重复发送，本轮不重试", false, details)
		} else {
			target.Status = domain.TargetSendFailed
			s.addTargetError(run, target, browser, "send_failed", domain.PhaseSend, "消息发送失败", false, map[string]any{"reason": sendErr.Error()})
		}
		finishTargetTiming(target)
		s.publishWithCounts(run)
		if target.Status == domain.TargetSendUnknown && run.Mode == "send" && hasRemainingTargets(run.Targets) {
			waitBetweenSendTargets(ctx)
		}
		return true
	}
	target.Timing.SendElapsedMS += time.Since(sendStarted).Milliseconds()
	if err := s.allowances.FinishTargetSend(run.ID, target.ConversationID, "sent", time.Now()); err != nil {
		target.Status = domain.TargetSendUnknown
		finishTargetTiming(target)
		s.addTargetError(run, target, browser, "send_outcome_save_failed", domain.PhaseConfirm, "发送结果未能保存，暂按结果未知保留额度", false, nil)
		if run.Mode == "send" && hasRemainingTargets(run.Targets) {
			waitBetweenSendTargets(ctx)
		}
		return true
	}
	waitForPostSendPaint(ctx)
	target.ScreenshotURL = s.captureScreenshot(run.OwnerID, browser)
	target.Status = domain.TargetSent
	sentAt := time.Now().UTC()
	target.SentAt = &sentAt
	target.UpdatedAt = sentAt
	finishTargetTiming(target)
	s.publishWithCounts(run)
	if run.Mode == "send" && hasRemainingTargets(run.Targets) {
		waitBetweenSendTargets(ctx)
	}
	return true
}
