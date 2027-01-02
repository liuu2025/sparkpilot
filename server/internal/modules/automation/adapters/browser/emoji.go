package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"sparkpilot/server/internal/modules/automation/application"
	"sparkpilot/server/internal/modules/automation/domain"
)

const (
	emojiButtonSelector     = `.messageMsgInputiconAction`
	emojiItemSelector       = `.emojiEmojiItememojiItem`
	emojiItemImgBoxSelector = `.emojiEmojiItemimgBox`
	emojiItemNameSelector   = `.emojiEmojiItememojiItemDesc`
	emojiPanelTimeout       = 5 * time.Second
	emojiImgWaitTimeout     = 1500 * time.Millisecond
)

type emojiConfirmState int

const (
	emojiConfirmPending emojiConfirmState = iota
	emojiConfirmMatched
	emojiConfirmMismatch
)

func checkEmojiMessageConfirmed(before, after messageMarker, expectedName string) emojiConfirmState {
	if !isNewConfirmedMessage(before, after) {
		return emojiConfirmPending
	}
	if after.Type == 5 && strings.TrimSpace(after.DisplayName) == strings.TrimSpace(expectedName) {
		return emojiConfirmMatched
	}
	return emojiConfirmMismatch
}

func (c *Client) openEmojiPanel(ctx context.Context) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	items := c.page.Locator(emojiItemSelector)
	if count, err := items.Count(); err == nil && count > 0 {
		return false, nil
	}
	btnCount, err := c.waitEmojiButtons(ctx, 2500*time.Millisecond)
	if err != nil {
		return false, err
	}
	if btnCount == 0 {
		return false, application.ErrEmojiButtonMissing
	}
	buttons := c.page.Locator(emojiButtonSelector)
	for i := 0; i < btnCount; i++ {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		btn := buttons.Nth(i)
		// Skip obvious non-emoji action triggers (file/image/video/voice inputs).
		skip, _ := btn.Evaluate(`el => {
		  if (!el) return true;
		  const rect = el.getBoundingClientRect();
		  if (rect.width === 0 || rect.height === 0) return true;
		  if (el.querySelector('input[type="file"]')) return true;
		  const label = String(el.getAttribute('aria-label') || el.getAttribute('title') || '').toLowerCase();
		  if (/图片|视频|文件|语音|红包|通话|image|video|file|audio|voice/.test(label)) return true;
		  return false;
		}`, nil)
		if skipBool, ok := skip.(bool); ok && skipBool {
			continue
		}
		if _, clickErr := btn.Evaluate(`el => {
		  el.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, cancelable: true }));
		  el.dispatchEvent(new MouseEvent('mouseup', { bubbles: true, cancelable: true }));
		  el.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }));
		}`, nil); clickErr != nil {
			continue
		}
		wait := emojiPanelTimeout
		if btnCount > 1 && i < btnCount-1 {
			wait = 2 * time.Second
		}
		if c.waitEmojiItems(ctx, wait) {
			c.waitEmojiImages(ctx, emojiImgWaitTimeout)
			return true, nil
		}
		_ = c.page.Keyboard().Press("Escape")
		_ = waitForEditor(ctx, 120*time.Millisecond)
	}
	return false, application.ErrEmojiPanelTimeout
}

func (c *Client) closeEmojiPanel(ctx context.Context, openedByUs bool) {
	if !openedByUs || c.page == nil {
		return
	}
	_ = c.page.Keyboard().Press("Escape")
	_ = waitForEditor(ctx, 150*time.Millisecond)
	if count, err := c.page.Locator(emojiItemSelector).Count(); err == nil && count > 0 {
		btns := c.page.Locator(emojiButtonSelector)
		if btnCount, btnErr := btns.Count(); btnErr == nil && btnCount > 0 {
			_, _ = btns.First().Evaluate(`el => el && el.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }))`, nil)
			_ = waitForEditor(ctx, 120*time.Millisecond)
		}
	}
}

func (c *Client) waitEmojiButtons(ctx context.Context, timeout time.Duration) (int, error) {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		count, err := c.page.Locator(emojiButtonSelector).Count()
		if err == nil && count > 0 {
			return count, nil
		}
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-deadline.C:
			return 0, nil
		case <-ticker.C:
		}
	}
}

func (c *Client) waitEmojiItems(ctx context.Context, timeout time.Duration) bool {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		count, err := c.page.Locator(emojiItemSelector).Count()
		if err == nil && count > 0 {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-deadline.C:
			return false
		case <-ticker.C:
		}
	}
}

func (c *Client) waitEmojiImages(ctx context.Context, timeout time.Duration) {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		ready, err := c.page.Evaluate(`([itemSel, nameSel]) => {
		  const items = Array.from(document.querySelectorAll(itemSel));
		  if (!items.length) return false;
		  return items.every(item => {
		    const desc = item.querySelector(nameSel);
		    const img = item.querySelector('img');
		    const name = desc ? String(desc.textContent || '').trim() : '';
		    const url = img ? String(img.currentSrc || img.getAttribute('src') || '').trim() : '';
		    return !name || !!url;
		  });
		}`, []any{emojiItemSelector, emojiItemNameSelector})
		if err == nil {
			if ok, _ := ready.(bool); ok {
				return
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-deadline.C:
			return
		case <-ticker.C:
		}
	}
}

func (c *Client) ListOfficialEmojis(ctx context.Context) ([]domain.OfficialEmojiItem, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.page == nil {
		return nil, errors.New("chat page unavailable")
	}
	state, err := c.State(ctx)
	if err != nil {
		return nil, err
	}
	prevID := state.CurrentID
	switchedID := ""
	if btnCount, _ := c.page.Locator(emojiButtonSelector).Count(); btnCount == 0 {
		candidateID := ""
		if state.AccountUID != "" {
			selfID := "0:1:" + state.AccountUID + ":" + state.AccountUID
			for _, conv := range state.Conversations {
				if conv.ID == selfID {
					candidateID = selfID
					break
				}
			}
		}
		if candidateID == "" {
			for _, conv := range state.Conversations {
				if conv.Type == 1 || conv.Type == 2 {
					candidateID = conv.ID
					break
				}
			}
		}
		if candidateID != "" {
			if openErr := c.DirectOpen(ctx, candidateID); openErr == nil {
				switchedID = candidateID
			}
		}
	}
	if switchedID != "" && prevID != "" && prevID != switchedID {
		defer func() {
			_ = c.DirectOpen(context.Background(), prevID)
		}()
	}

	openedByUs, err := c.openEmojiPanel(ctx)
	if err != nil {
		return nil, err
	}
	defer c.closeEmojiPanel(ctx, openedByUs)

	raw, err := c.page.Evaluate(`([itemSel, nameSel]) => {
	  const out = [];
	  for (const item of document.querySelectorAll(itemSel)) {
	    const desc = item.querySelector(nameSel);
	    const img = item.querySelector('img');
	    const name = desc ? String(desc.textContent || '').trim() : '';
	    const url = img ? String(img.currentSrc || img.getAttribute('src') || '').trim() : '';
	    if (name) out.push({ name, url });
	  }
	  return out;
	}`, []any{emojiItemSelector, emojiItemNameSelector})
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}
	var scraped []struct {
		Name string `json:"name"`
		URL  string `json:"url"`
	}
	if err = json.Unmarshal(encoded, &scraped); err != nil {
		return nil, err
	}
	counts := make(map[string]int, len(scraped))
	for _, item := range scraped {
		name := strings.TrimSpace(item.Name)
		if name != "" {
			counts[name]++
		}
	}
	seen := make(map[string]struct{}, len(counts))
	result := make([]domain.OfficialEmojiItem, 0, len(counts))
	for _, item := range scraped {
		name := strings.TrimSpace(item.Name)
		if name == "" {
			continue
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		result = append(result, domain.OfficialEmojiItem{
			Name:      name,
			URL:       strings.TrimSpace(item.URL),
			Duplicate: counts[name] > 1,
		})
	}
	return result, nil
}

func (c *Client) SendEmoji(ctx context.Context, targetID, emojiName string) error {
	return c.sendEmoji(ctx, targetID, emojiName, true)
}

func (c *Client) SendEmojiUnpinned(ctx context.Context, targetID, emojiName string) error {
	return c.sendEmoji(ctx, targetID, emojiName, false)
}

func (c *Client) sendEmoji(ctx context.Context, targetID, emojiName string, requirePinned bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	targetName := strings.TrimSpace(emojiName)
	if targetName == "" {
		return application.ErrEmojiNotFound
	}
	before, err := c.lastMessageMarker()
	if err != nil {
		return fmt.Errorf("read previous message marker: %w", err)
	}
	openedByUs, err := c.openEmojiPanel(ctx)
	if err != nil {
		return err
	}
	defer c.closeEmojiPanel(ctx, openedByUs)

	matchCountRaw, err := c.page.Evaluate(`([itemSel, nameSel, targetName]) => {
	  let matches = 0;
	  for (const item of document.querySelectorAll(itemSel)) {
	    const desc = item.querySelector(nameSel);
	    const name = desc ? String(desc.textContent || '').trim() : '';
	    if (name === targetName) matches++;
	  }
	  return matches;
	}`, []any{emojiItemSelector, emojiItemNameSelector, targetName})
	if err != nil {
		return fmt.Errorf("scan official emoji panel: %w", err)
	}
	matchCount := 0
	if n, ok := matchCountRaw.(int); ok {
		matchCount = n
	} else if f, ok := matchCountRaw.(float64); ok {
		matchCount = int(f)
	}
	if matchCount == 0 {
		return application.ErrEmojiNotFound
	}
	if matchCount > 1 {
		return application.ErrEmojiAmbiguous
	}

	state, err := c.State(ctx)
	if err != nil {
		return fmt.Errorf("verify conversation immediately before emoji send: %w", err)
	}
	if state.CurrentID != targetID {
		return application.ErrConversationChanged
	}
	if requirePinned {
		pinned := false
		for _, conv := range state.Conversations {
			if conv.ID == targetID {
				pinned = conv.Pinned
				break
			}
		}
		if !pinned {
			return application.ErrTargetUnpinned
		}
	}

	clickRes, err := c.page.Evaluate(`([itemSel, boxSel, nameSel, targetName]) => {
	  const matches = [];
	  for (const item of document.querySelectorAll(itemSel)) {
	    const desc = item.querySelector(nameSel);
	    const name = desc ? String(desc.textContent || '').trim() : '';
	    if (name === targetName) matches.push(item);
	  }
	  if (matches.length === 0) return { ok: false, error: 'not_found' };
	  if (matches.length > 1) return { ok: false, error: 'ambiguous' };
	  const item = matches[0];
	  item.scrollIntoView({ block: 'nearest' });
	  const target = item.querySelector('img') || item.querySelector(boxSel) || item;
	  target.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, cancelable: true }));
	  target.dispatchEvent(new MouseEvent('mouseup', { bubbles: true, cancelable: true }));
	  target.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }));
	  return { ok: true };
	}`, []any{emojiItemSelector, emojiItemImgBoxSelector, emojiItemNameSelector, targetName})
	if err != nil {
		return &application.SendUnknownError{
			Reason: "click official emoji failed",
			Details: map[string]any{
				"before_server_id": before.ServerID,
				"emoji_name":       targetName,
				"submit_error":     err.Error(),
			},
		}
	}
	if m, ok := clickRes.(map[string]any); ok {
		if okFlag, _ := m["ok"].(bool); !okFlag {
			switch m["error"] {
			case "not_found":
				return application.ErrEmojiNotFound
			case "ambiguous":
				return application.ErrEmojiAmbiguous
			default:
				return errors.New("click official emoji rejected")
			}
		}
	}

	confirmStarted := time.Now()
	deadline := time.NewTimer(20 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	var lastAfter messageMarker
	var lastMarkerErr string
	for {
		select {
		case <-ctx.Done():
			return &application.SendUnknownError{
				Reason: "context cancelled while confirming emoji",
				Details: map[string]any{
					"before_server_id":          before.ServerID,
					"after_server_id":           lastAfter.ServerID,
					"after_status":              lastAfter.Status,
					"after_flight_status":       lastAfter.FlightStatus,
					"after_type":                lastAfter.Type,
					"after_display_name":        lastAfter.DisplayName,
					"expected_display_name":     targetName,
					"before_server_create_time": before.ServerCreateTime,
					"after_server_create_time":  lastAfter.ServerCreateTime,
					"marker_error":              lastMarkerErr,
					"waited_ms":                 time.Since(confirmStarted).Milliseconds(),
				},
			}
		case <-deadline.C:
			return &application.SendUnknownError{
				Reason: "emoji confirmation timed out",
				Details: map[string]any{
					"before_server_id":          before.ServerID,
					"after_server_id":           lastAfter.ServerID,
					"after_status":              lastAfter.Status,
					"after_flight_status":       lastAfter.FlightStatus,
					"after_type":                lastAfter.Type,
					"after_display_name":        lastAfter.DisplayName,
					"expected_display_name":     targetName,
					"before_server_create_time": before.ServerCreateTime,
					"after_server_create_time":  lastAfter.ServerCreateTime,
					"marker_error":              lastMarkerErr,
					"waited_ms":                 time.Since(confirmStarted).Milliseconds(),
				},
			}
		case <-ticker.C:
			after, markerErr := c.lastMessageMarker()
			if markerErr != nil {
				lastMarkerErr = markerErr.Error()
				continue
			}
			lastMarkerErr = ""
			lastAfter = after
			switch checkEmojiMessageConfirmed(before, after, targetName) {
			case emojiConfirmMatched:
				return nil
			case emojiConfirmMismatch:
				return &application.EmojiMismatchError{
					ExpectedName: targetName,
					ActualType:   after.Type,
					ActualName:   after.DisplayName,
				}
			}
		}
	}
}
