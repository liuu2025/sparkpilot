package browser

import (
	"context"
	"errors"
	"sparkpilot/server/internal/modules/automation/application"
	"time"
)

// DirectOpen switches to targetID via the Douyin IM conversationStore without
// scrolling the virtualized left list, then waits until the target conversation
// is active and the unique message editor is mounted.
func (c *Client) DirectOpen(ctx context.Context, targetID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if c.page == nil {
		return errors.New("chat page unavailable")
	}
	state, err := c.State(ctx)
	if err != nil {
		return err
	}
	if state.CurrentID == targetID {
		count, countErr := c.page.Locator(messageEditorSelector).Count()
		if countErr == nil && count == 1 {
			return nil
		}
	}
	value, err := c.page.Evaluate(`async (targetID) => {
      const key = Object.keys(window).find(name => name.startsWith('__VMOK_@pc-im/im:'));
      if (!key) return { ok: false, reason: 'im_container_unavailable' };
      const factory = await Promise.race([
        window[key].get('.'),
        new Promise((_, reject) => setTimeout(() => reject(new Error('timeout')), 3000))
      ]);
      const context = factory().Context.getInstance();
      const store = context?.store?.conversationStore;
      const manager = context?.imSdkService?.conversationManager;
      if (!store || !manager || typeof store.setCurConversation !== 'function') {
        return { ok: false, reason: 'direct_open_unavailable' };
      }
      const conversation = manager.getConversationById?.(targetID);
      if (!conversation) return { ok: false, reason: 'conversation_not_found' };
      store.setCurConversation(conversation);
      return { ok: true, current_id: String(store.curConversationId || '') };
    }`, targetID)
	if err != nil {
		return err
	}
	if resultMap, ok := value.(map[string]any); ok {
		if okFlag, _ := resultMap["ok"].(bool); !okFlag {
			reason, _ := resultMap["reason"].(string)
			if reason == "" {
				reason = "direct_open_failed"
			}
			return errors.New(reason)
		}
	}
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(80 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return errors.New("direct open did not mount editor for target conversation")
		case <-ticker.C:
			current, currentErr := c.State(ctx)
			if currentErr != nil || current.CurrentID != targetID {
				continue
			}
			count, countErr := c.page.Locator(messageEditorSelector).Count()
			if countErr == nil && count == 1 {
				return nil
			}
		}
	}
}

func (c *Client) LocateAndOpen(ctx context.Context, targetID string, index int) error {
	state, err := c.State(ctx)
	if err != nil {
		return err
	}
	if state.CurrentID == targetID {
		return nil
	}
	if index < 0 || index >= len(state.SortedIDs) || state.SortedIDs[index] != targetID {
		return errors.New("live index changed")
	}
	_, err = c.page.Evaluate(`([index, count]) => {
      const list = document.querySelector('.conversationConversationListwrapper');
      if (!list || count < 1) return false;
      const max = Math.max(0, list.scrollHeight - list.clientHeight);
      list.scrollTop = count === 1 ? 0 : max * index / (count - 1);
      return true;
    }`, []any{index, len(state.SortedIDs)})
	if err != nil {
		return err
	}
	timer := time.NewTimer(700 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
	}

	const maxScrollAdjustments = 3
	readableRows := 0
	for adjust := 0; adjust <= maxScrollAdjustments; adjust++ {
		refreshed, stateErr := c.State(ctx)
		if stateErr != nil {
			return stateErr
		}
		if index >= len(refreshed.SortedIDs) || refreshed.SortedIDs[index] != targetID {
			return errors.New("live index changed while rendering")
		}
		rows := c.page.Locator(`[data-e2e="conversation-item"]`)
		count, countErr := rows.Count()
		if countErr != nil {
			return countErr
		}
		readableRows = 0
		minVisibleIndex, maxVisibleIndex := len(refreshed.SortedIDs), -1
		indexMap := make(map[string]int, len(refreshed.SortedIDs))
		for idx, id := range refreshed.SortedIDs {
			indexMap[id] = idx
		}
		for rowIndex := 0; rowIndex < count; rowIndex++ {
			row := rows.Nth(rowIndex)
			value, evaluateErr := row.Evaluate(`row => {
        const key = Object.keys(row).find(name => name.startsWith('__reactFiber$'));
        let fiber = key ? row[key] : null;
        for (let depth = 0; fiber && depth < 16; depth++, fiber = fiber.return) {
          const id = fiber.memoizedProps?.virtualItem?.id;
          if (typeof id === 'string' && id) return id;
        }
        return '';
      }`, nil)
			if evaluateErr != nil {
				continue
			}
			rowID, _ := value.(string)
			if rowID == "" {
				continue
			}
			readableRows++
			if visIdx, ok := indexMap[rowID]; ok {
				if visIdx < minVisibleIndex {
					minVisibleIndex = visIdx
				}
				if visIdx > maxVisibleIndex {
					maxVisibleIndex = visIdx
				}
			}
			if rowID != targetID {
				continue
			}
			latest, latestErr := c.State(ctx)
			if latestErr != nil {
				return latestErr
			}
			if index >= len(latest.SortedIDs) || latest.SortedIDs[index] != targetID {
				return errors.New("live index changed before click")
			}
			if err = row.Click(); err != nil {
				return err
			}
			deadline := time.NewTimer(6 * time.Second)
			defer deadline.Stop()
			ticker := time.NewTicker(150 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-deadline.C:
					return errors.New("current conversation did not settle on target")
				case <-ticker.C:
					current, currentErr := c.State(ctx)
					if currentErr == nil && current.CurrentID == targetID {
						return nil
					}
				}
			}
		}
		if readableRows == 0 || adjust == maxScrollAdjustments || maxVisibleIndex < 0 {
			break
		}
		// Directional small-step adjustment when proportional jump lands slightly off.
		direction := 0
		if index < minVisibleIndex {
			direction = -1
		} else if index > maxVisibleIndex {
			direction = 1
		} else {
			break
		}
		_, _ = c.page.Evaluate(`(direction) => {
      const list = document.querySelector('.conversationConversationListwrapper');
      if (!list) return false;
      const step = Math.max(240, Math.round(list.clientHeight * 0.6));
      list.scrollTop = Math.max(0, Math.min(list.scrollHeight - list.clientHeight, list.scrollTop + direction * step));
      return true;
    }`, direction)
		adjTimer := time.NewTimer(400 * time.Millisecond)
		select {
		case <-ctx.Done():
			adjTimer.Stop()
			return ctx.Err()
		case <-adjTimer.C:
		}
	}
	if readableRows == 0 {
		return application.ErrRowIdentityUnavailable
	}
	return errors.New("target row is not currently rendered")
}
