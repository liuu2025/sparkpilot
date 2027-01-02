package application

import (
	"context"
	"errors"
	"log"
	"strings"
	automationapp "sparkpilot/server/internal/modules/automation/application"
	automationdomain "sparkpilot/server/internal/modules/automation/domain"
	"sparkpilot/server/internal/modules/sendtask/domain"
	"time"
)

var (
	ErrSnapshotSyncActive      = errors.New("该抖音号正在同步会话快照，请稍后再试")
	ErrSnapshotUnavailable     = errors.New("会话快照服务不可用")
	ErrSnapshotInvalidMode     = errors.New("目标模式无效")
	ErrSnapshotInvalidKey      = errors.New("包含无效的会话选项")
	ErrNoSelectedTargets       = errors.New("当前已切换为自选发送模式，但尚未勾选任何发送目标")
	ErrSnapshotInvalidContent  = errors.New("发送内容配置无效")
)

type SnapshotRepository interface {
	GetSnapshot(ownerID, douyinUID string) (domain.ConversationSnapshot, error)
	MarkSyncStarted(ownerID, douyinUID string, at time.Time) (int64, error)
	MarkSyncFailed(bindingID int64, message string, at time.Time) error
	SaveSyncResult(bindingID int64, douyinUID string, result domain.SyncResult, at time.Time) (domain.ConversationSnapshot, error)
	UpdateSelection(ownerID, douyinUID, targetMode string, selectedKeys []string, at time.Time) (domain.ConversationSnapshot, error)
	UpdateTargetContents(ownerID, douyinUID string, updates []domain.SnapshotTargetContentItem, at time.Time) (domain.ConversationSnapshot, error)
	ExecutionTargetConfig(ownerID, douyinUID string) (string, []domain.ExecutionTarget, error)
	ResolveAdminOwner(adminID, douyinUID string) (string, error)
	AuditAdminAction(adminID, ownerID, douyinUID, action string) error
}

type SnapshotDisplayNameUpdater interface {
	UpdateDisplayName(bindingID int64, conversationID, displayName string, at time.Time) error
}

func (s *Service) SetSnapshots(repo SnapshotRepository) { s.snapshots = repo }

func (s *Service) GetSnapshot(ownerID, douyinUID string) (domain.ConversationSnapshot, error) {
	if s.snapshots == nil {
		return domain.ConversationSnapshot{}, ErrSnapshotUnavailable
	}
	return s.snapshots.GetSnapshot(ownerID, douyinUID)
}

func (s *Service) GetAdminSnapshot(adminID, douyinUID string) (domain.ConversationSnapshot, error) {
	if s.snapshots == nil {
		return domain.ConversationSnapshot{}, ErrSnapshotUnavailable
	}
	ownerID, err := s.snapshots.ResolveAdminOwner(adminID, douyinUID)
	if err != nil {
		return domain.ConversationSnapshot{}, ErrAccountNotFound
	}
	return s.snapshots.GetSnapshot(ownerID, douyinUID)
}

func (s *Service) UpdateSnapshotSelection(ownerID, douyinUID string, input domain.SnapshotSelectionUpdate) (domain.ConversationSnapshot, error) {
	if s.snapshots == nil {
		return domain.ConversationSnapshot{}, ErrSnapshotUnavailable
	}
	if input.TargetMode != domain.TargetModePinned && input.TargetMode != domain.TargetModeSelected {
		return domain.ConversationSnapshot{}, ErrSnapshotInvalidMode
	}
	return s.snapshots.UpdateSelection(ownerID, douyinUID, input.TargetMode, input.SelectedKeys, time.Now().UTC())
}

func (s *Service) UpdateSnapshotTargetContents(ownerID, douyinUID string, input domain.SnapshotTargetsContentUpdate) (domain.ConversationSnapshot, error) {
	if s.snapshots == nil {
		return domain.ConversationSnapshot{}, ErrSnapshotUnavailable
	}
	if len(input.Updates) == 0 {
		return domain.ConversationSnapshot{}, ErrSnapshotInvalidContent
	}
	for _, item := range input.Updates {
		mode := item.ContentMode
		if mode == "" {
			mode = domain.ContentModeDefault
		}
		switch mode {
		case domain.ContentModeDefault:
		case domain.ContentModeText:
			if strings.TrimSpace(item.MessageText) == "" {
				return domain.ConversationSnapshot{}, errors.New("自定义文本消息不能为空")
			}
			tf := item.MessageTimeFormat
			if tf == "" {
				tf = "none"
			}
			if tf != "none" && tf != "full" && tf != "compact" {
				return domain.ConversationSnapshot{}, errors.New("消息时间格式无效")
			}
		case domain.ContentModeEmoji:
			name := strings.TrimSpace(item.EmojiName)
			if name == "" {
				return domain.ConversationSnapshot{}, errors.New("请选择一个可用的官方表情")
			}
			if s.emojis != nil {
				usable, reason, err := s.emojis.CheckUsable(name)
				if err != nil {
					return domain.ConversationSnapshot{}, err
				}
				if !usable {
					switch reason {
					case "emoji_disabled":
						return domain.ConversationSnapshot{}, errors.New("该表情已停用，请重选")
					case "emoji_unavailable":
						return domain.ConversationSnapshot{}, errors.New("该表情已下架或不可用，请重选")
					default:
						return domain.ConversationSnapshot{}, errors.New("未找到该官方表情，请重选")
					}
				}
			}
		default:
			return domain.ConversationSnapshot{}, ErrSnapshotInvalidContent
		}
	}
	return s.snapshots.UpdateTargetContents(ownerID, douyinUID, input.Updates, time.Now().UTC())
}

func (s *Service) ExecutionTargetConfig(ownerID, douyinUID string) (string, []domain.ExecutionTarget, error) {
	if s.snapshots == nil {
		return domain.TargetModePinned, nil, nil
	}
	return s.snapshots.ExecutionTargetConfig(ownerID, douyinUID)
}

func (s *Service) StartSnapshotSync(ownerID, douyinUID string) (domain.ConversationSnapshot, error) {
	if s.snapshots == nil {
		return domain.ConversationSnapshot{}, ErrSnapshotUnavailable
	}
	active, activeErr := s.credentials.AccountActive(ownerID, douyinUID)
	if activeErr != nil || !active {
		return domain.ConversationSnapshot{}, ErrAccountNotFound
	}
	if err := s.ensureCredentialRunnable(ownerID, douyinUID); err != nil {
		return domain.ConversationSnapshot{}, err
	}
	state, err := s.credentials.StorageState(ownerID, douyinUID)
	if err != nil {
		return domain.ConversationSnapshot{}, ErrAccountNotFound
	}
	s.mu.Lock()
	if s.syncing[douyinUID] {
		s.mu.Unlock()
		return domain.ConversationSnapshot{}, ErrSnapshotSyncActive
	}
	s.syncing[douyinUID] = true
	s.mu.Unlock()

	bindingID, err := s.snapshots.MarkSyncStarted(ownerID, douyinUID, time.Now().UTC())
	if err != nil {
		s.clearSyncing(douyinUID)
		return domain.ConversationSnapshot{}, err
	}
	snapshot, err := s.snapshots.GetSnapshot(ownerID, douyinUID)
	if err != nil {
		s.clearSyncing(douyinUID)
		return domain.ConversationSnapshot{}, err
	}
	go s.runSnapshotSync(bindingID, ownerID, douyinUID, state)
	return snapshot, nil
}

func (s *Service) StartAdminSnapshotSync(adminID, douyinUID string) (domain.ConversationSnapshot, error) {
	if s.snapshots == nil {
		return domain.ConversationSnapshot{}, ErrSnapshotUnavailable
	}
	ownerID, err := s.snapshots.ResolveAdminOwner(adminID, douyinUID)
	if err != nil {
		return domain.ConversationSnapshot{}, ErrAccountNotFound
	}
	snapshot, err := s.StartSnapshotSync(ownerID, douyinUID)
	if err != nil {
		return domain.ConversationSnapshot{}, err
	}
	if err = s.snapshots.AuditAdminAction(adminID, ownerID, douyinUID, "admin_sync_conversation_snapshot"); err != nil {
		log.Printf("record admin snapshot sync audit: %v", err)
	}
	return snapshot, nil
}

func (s *Service) clearSyncing(douyinUID string) {
	s.mu.Lock()
	delete(s.syncing, douyinUID)
	s.mu.Unlock()
}

func (s *Service) runSnapshotSync(bindingID int64, ownerID, douyinUID string, storageState []byte) {
	defer s.clearSyncing(douyinUID)
	s.coordinator.Lock()
	defer s.coordinator.Unlock()

	started := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	browser := s.factory()
	defer browser.Close()

	if err := browser.Open(ctx, storageState, douyinUID); err != nil {
		s.failSnapshotSync(bindingID, ownerID, douyinUID, browser, err)
		return
	}
	var pageState automationdomain.PageState
	var syncComplete bool
	var err error
	if syncer, ok := browser.(automationapp.SnapshotSyncer); ok {
		pageState, syncComplete, err = syncer.SyncFullSnapshot(ctx, nil)
	} else {
		pageState, err = browser.WaitReady(ctx)
		syncComplete = err == nil
	}
	if err != nil {
		s.failSnapshotSync(bindingID, ownerID, douyinUID, browser, err)
		return
	}
	if pageState.AccountUID != douyinUID {
		_ = s.snapshots.MarkSyncFailed(bindingID, "当前登录账号与平台绑定的抖音号不一致", time.Now().UTC())
		return
	}
	result := buildSyncResult(pageState, syncComplete, time.Since(started).Milliseconds())
	if _, saveErr := s.snapshots.SaveSyncResult(bindingID, douyinUID, result, time.Now().UTC()); saveErr != nil {
		_ = s.snapshots.MarkSyncFailed(bindingID, "保存会话快照失败", time.Now().UTC())
		return
	}
	if s.credentialStatus != nil {
		now := time.Now().UTC()
		_ = s.credentialStatus.SaveCredentialResult(ownerID, douyinUID, automationdomain.CredentialResult{
			Status: "valid", CheckedAt: now, LastValidAt: &now, Message: "登录凭证有效",
		})
	}
}

func (s *Service) failSnapshotSync(bindingID int64, ownerID, douyinUID string, browser Browser, err error) {
	_, message, _, _ := initializationFailure(browser, err)
	_ = s.snapshots.MarkSyncFailed(bindingID, message, time.Now().UTC())
	if s.credentialStatus != nil {
		var initErr *automationapp.InitializationError
		if errors.As(err, &initErr) && (initErr.Code == "credential_invalid" || initErr.Code == "credential_account_mismatch") {
			now := time.Now().UTC()
			status := "invalid"
			if initErr.Code == "credential_account_mismatch" {
				status = "mismatch"
			}
			_ = s.credentialStatus.SaveCredentialResult(ownerID, douyinUID, automationdomain.CredentialResult{
				Status: status, CheckedAt: now, Message: initErr.Message,
			})
		}
	}
}

func buildSyncResult(state automationdomain.PageState, syncComplete bool, elapsedMS int64) domain.SyncResult {
	sortedIndex := make(map[string]int, len(state.SortedIDs))
	for i, id := range state.SortedIDs {
		sortedIndex[id] = i
	}
	result := domain.SyncResult{
		TotalConvCount: len(state.Conversations),
		SortedCount:    len(state.SortedIDs),
		SyncComplete:   syncComplete,
		SyncElapsedMS:  elapsedMS,
		Items:          make([]domain.SyncedConversation, 0, len(state.SortedIDs)),
	}
	for _, conv := range state.Conversations {
		if conv.Pinned && (conv.Type == 1 || conv.Type == 2) {
			result.PinnedCount++
		}
		if conv.Type != 1 && conv.Type != 2 {
			continue
		}
		idx, inSorted := sortedIndex[conv.ID]
		if !inSorted {
			continue
		}
		if conv.Type == 1 {
			result.DirectCount++
		} else {
			result.GroupCount++
		}
		var memberCount *int
		if conv.MemberCount != nil {
			v := *conv.MemberCount
			memberCount = &v
		}
		result.Items = append(result.Items, domain.SyncedConversation{
			ConversationID:   conv.ID,
			ShortID:          conv.ShortID,
			ConversationType: conv.Type,
			DisplayName:      conv.Name,
			MemberCount:      memberCount,
			Pinned:           conv.Pinned,
			SortedIndex:      idx,
		})
	}
	return result
}
