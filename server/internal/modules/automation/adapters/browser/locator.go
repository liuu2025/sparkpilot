package browser

import (
	"context"
	"errors"
	"sparkpilot/server/internal/modules/automation/application"
	"time"
)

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
	refreshed, err := c.State(ctx)
	if err != nil {
		return err
	}
	if index >= len(refreshed.SortedIDs) || refreshed.SortedIDs[index] != targetID {
		return errors.New("live index changed while rendering")
	}
	rows := c.page.Locator(`[data-e2e="conversation-item"]`)
	count, err := rows.Count()
	if err != nil {
		return err
	}
	readableRows := 0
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
		if rowID != targetID {
			continue
		}
		latest, stateErr := c.State(ctx)
		if stateErr != nil {
			return stateErr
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
	if readableRows == 0 {
		return application.ErrRowIdentityUnavailable
	}
	return errors.New("target row is not currently rendered")
}
