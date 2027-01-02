package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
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

const emojiClockSkewToleranceMS int64 = 60_000

func parseTimestampStringMS(raw string) int64 {
	s := strings.TrimSpace(raw)
	if s == "" || s == "0" {
		return 0
	}
	if v, err := strconv.ParseInt(s, 10, 64); err == nil {
		switch {
		case v >= 1_000_000_000_000_000:
			return v / 1000
		case v >= 1_000_000_000_000:
			return v
		case v >= 1_000_000_000:
			return v * 1000
		default:
			return 0
		}
	}
	jsDateCandidate := s
	if idx := strings.Index(jsDateCandidate, " ("); idx > 0 {
		jsDateCandidate = strings.TrimSpace(jsDateCandidate[:idx])
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "Mon Jan 02 2006 15:04:05 GMT-0700", "Mon Jan 2 2006 15:04:05 GMT-0700"} {
		if t, err := time.Parse(layout, jsDateCandidate); err == nil {
			return t.UnixMilli()
		}
	}
	return 0
}

func markerTimestampMS(m messageMarker) int64 {
	if ts := parseTimestampStringMS(m.ServerCreateTime); ts > 0 {
		return ts
	}
	return parseTimestampStringMS(m.CreatedAt)
}

func maxMarkerTimestampMS(before messageMarker, recent []messageMarker) int64 {
	maxTS := markerTimestampMS(before)
	for _, m := range recent {
		if ts := markerTimestampMS(m); ts > maxTS {
			maxTS = ts
		}
	}
	return maxTS
}

func isNewEmojiServerConfirmed(before messageMarker, beforeIDs map[string]struct{}, beforeMaxTS, clickStartedMS int64, after messageMarker, expectedSender string) bool {
	if after.ServerID == "" || after.ServerID == "0" {
		return false
	}
	if after.ServerID == before.ServerID {
		return false
	}
	if _, existed := beforeIDs[after.ServerID]; existed {
		return false
	}
	if after.Status != "0" || after.FlightStatus < 3 {
		return false
	}
	if expectedSender != "" && after.Sender != "" && after.Sender != expectedSender {
		return false
	}
	afterTS := markerTimestampMS(after)
	if afterTS <= 0 {
		return false
	}
	if clickStartedMS > 0 && afterTS < clickStartedMS-emojiClockSkewToleranceMS {
		return false
	}
	if beforeMaxTS > 0 && afterTS <= beforeMaxTS {
		return false
	}
	return true
}

func checkEmojiCandidatesConfirmed(before messageMarker, beforeIDs map[string]struct{}, beforeMaxTS, clickStartedMS int64, candidates []messageMarker, expectedName, expectedSender string) emojiConfirmState {
	targetName := strings.TrimSpace(expectedName)
	var mismatchFound bool
	for _, after := range candidates {
		if !isNewEmojiServerConfirmed(before, beforeIDs, beforeMaxTS, clickStartedMS, after, expectedSender) {
			continue
		}
		if after.Type != 5 {
			// Ignore non-emoji new messages (e.g., type=1 system/reply notices)
			// so confirmation keeps waiting instead of aborting early.
			continue
		}
		if strings.TrimSpace(after.DisplayName) == targetName {
			return emojiConfirmMatched
		}
		mismatchFound = true
	}
	if mismatchFound {
		return emojiConfirmMismatch
	}
	return emojiConfirmPending
}

type emojiSnapshot struct {
	CurrentUID  string          `json:"current_uid"`
	LastMessage messageMarker   `json:"last_message"`
	Recent      []messageMarker `json:"recent"`
}

func (c *Client) readEmojiSnapshot() (emojiSnapshot, error) {
	value, err := c.page.Evaluate(`async () => {
      const key = Object.keys(window).find(name => name.startsWith('__VMOK_@pc-im/im:'));
      if (!key) throw new Error('im container unavailable');
      const factory = await window[key].get('.');
      const context = factory().Context.getInstance();
      const manager = context?.imSdkService?.conversationManager;
      const store = context?.store?.conversationStore;
      const currentID = String(store?.curConversationId || '');
      const currentUID = String(context?.store?.usersInfoStore?.curLoginUserInfo?.uid || '');
      const conversation = manager?.getAllConversationList?.().find(item => String(item?.id || '') === currentID);
      const normalizeTimestamp = (value) => {
        if (value == null || value === '') return '';
        if (value instanceof Date || (typeof value === 'object' && typeof value.getTime === 'function')) {
          const ms = value.getTime();
          return Number.isFinite(ms) && ms > 0 ? String(Math.trunc(ms)) : '';
        }
        if (typeof value === 'number') {
          return Number.isFinite(value) && value > 0 ? String(Math.trunc(value)) : '';
        }
        const str = String(value).trim();
        if (!str || str === '0') return '';
        if (/^\d+$/.test(str)) return str;
        const parsed = Date.parse(str);
        return Number.isFinite(parsed) && parsed > 0 ? String(Math.trunc(parsed)) : str;
      };
      const toMarker = (message) => {
        if (!message) return { server_id: '', status: '', flight_status: -1, msg_status: -1, server_create_time: '', created_at: '', sender: '', type: 0, display_name: '', content: '' };
        const ext = message?.ext && typeof message.ext === 'object' ? message.ext : {};
        const msgType = Number(message?.type || 0);
        let displayName = '';
        if (msgType === 5) {
          try {
            const parsed = typeof message?.content === 'string' ? JSON.parse(message.content || '{}') : (message?.content || {});
            if (parsed && typeof parsed.display_name === 'string') displayName = parsed.display_name;
          } catch {}
        }
        return {
          server_id: String(message?.serverId || ''),
          status: String(message?.serverStatus ?? ''),
          flight_status: message?.flightStatus == null ? -1 : Number(message.flightStatus),
          msg_status: message?.msgStatus == null ? -1 : Number(message.msgStatus),
          server_create_time: normalizeTimestamp(ext['s:server_message_create_time']),
          created_at: normalizeTimestamp(message?.createdAt),
          sender: String(message?.sender || ''),
          type: msgType,
          display_name: displayName,
          content: ''
        };
      };
      const recentRaw = [];
      const pushList = (list) => {
        if (!Array.isArray(list)) return;
        const start = Math.max(0, list.length - 15);
        for (let i = list.length - 1; i >= start; i--) {
          if (list[i]) recentRaw.push(list[i]);
        }
      };
      if (conversation?.lastMessage) recentRaw.push(conversation.lastMessage);
      try { pushList(conversation?.getMessageList?.()); } catch {}
      try { pushList(conversation?.messageList); } catch {}
      try { pushList(context?.imSdkService?.messageManager?.getMessageList?.(currentID)); } catch {}
      try { pushList(context?.store?.messageStore?.getMessageList?.(currentID)); } catch {}
      try {
        const msgMap = context?.store?.messageStore?.messageListMap;
        if (msgMap && typeof msgMap.get === 'function') pushList(msgMap.get(currentID));
        else if (msgMap && msgMap[currentID]) pushList(msgMap[currentID]);
      } catch {}
      const seen = new Set();
      const recent = [];
      for (const msg of recentRaw) {
        const m = toMarker(msg);
        const k = m.server_id + '|' + m.created_at + '|' + m.sender + '|' + m.type + '|' + m.display_name + '|' + m.flight_status;
        if (seen.has(k)) continue;
        seen.add(k);
        recent.push(m);
        if (recent.length >= 25) break;
      }
      return {
        current_uid: currentUID,
        last_message: toMarker(conversation?.lastMessage),
        recent
      };
    }`)
	if err != nil {
		return emojiSnapshot{}, err
	}
	data, err := json.Marshal(value)
	if err != nil {
		return emojiSnapshot{}, err
	}
	var snap emojiSnapshot
	if err = json.Unmarshal(data, &snap); err != nil {
		return emojiSnapshot{}, err
	}
	return snap, nil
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
	beforeSnap, err := c.readEmojiSnapshot()
	if err != nil {
		return fmt.Errorf("read previous message marker: %w", err)
	}
	before := beforeSnap.LastMessage
	beforeIDs := make(map[string]struct{}, len(beforeSnap.Recent)+1)
	if before.ServerID != "" && before.ServerID != "0" {
		beforeIDs[before.ServerID] = struct{}{}
	}
	for _, m := range beforeSnap.Recent {
		if m.ServerID != "" && m.ServerID != "0" {
			beforeIDs[m.ServerID] = struct{}{}
		}
	}
	expectedSender := beforeSnap.CurrentUID
	if expectedSender == "" {
		expectedSender = c.expectedUID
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

	beforeMaxTS := maxMarkerTimestampMS(before, beforeSnap.Recent)
	clickStartedMS := time.Now().UnixMilli()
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
	var lastScanned int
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
					"after_sender":              lastAfter.Sender,
					"after_created_at":          lastAfter.CreatedAt,
					"after_type":                lastAfter.Type,
					"after_display_name":        lastAfter.DisplayName,
					"expected_display_name":     targetName,
					"before_server_create_time": before.ServerCreateTime,
					"after_server_create_time":  lastAfter.ServerCreateTime,
					"before_max_ts":             beforeMaxTS,
					"click_started_ms":          clickStartedMS,
					"scanned_count":             lastScanned,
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
					"after_sender":              lastAfter.Sender,
					"after_created_at":          lastAfter.CreatedAt,
					"after_type":                lastAfter.Type,
					"after_display_name":        lastAfter.DisplayName,
					"expected_display_name":     targetName,
					"before_server_create_time": before.ServerCreateTime,
					"after_server_create_time":  lastAfter.ServerCreateTime,
					"before_max_ts":             beforeMaxTS,
					"click_started_ms":          clickStartedMS,
					"scanned_count":             lastScanned,
					"marker_error":              lastMarkerErr,
					"waited_ms":                 time.Since(confirmStarted).Milliseconds(),
				},
			}
		case <-ticker.C:
			snap, markerErr := c.readEmojiSnapshot()
			if markerErr != nil {
				lastMarkerErr = markerErr.Error()
				continue
			}
			lastMarkerErr = ""
			lastAfter = snap.LastMessage
			lastScanned = len(snap.Recent)
			if snap.CurrentUID != "" {
				expectedSender = snap.CurrentUID
			}
			candidates := make([]messageMarker, 0, len(snap.Recent)+1)
			candidates = append(candidates, snap.Recent...)
			candidates = append(candidates, snap.LastMessage)
			switch checkEmojiCandidatesConfirmed(before, beforeIDs, beforeMaxTS, clickStartedMS, candidates, targetName, expectedSender) {
			case emojiConfirmMatched:
				return nil
			case emojiConfirmMismatch:
				var actual messageMarker
				for _, cand := range candidates {
					if isNewEmojiServerConfirmed(before, beforeIDs, beforeMaxTS, clickStartedMS, cand, expectedSender) && cand.Type == 5 && strings.TrimSpace(cand.DisplayName) != targetName {
						actual = cand
						break
					}
				}
				return &application.EmojiMismatchError{
					ExpectedName: targetName,
					ActualType:   actual.Type,
					ActualName:   actual.DisplayName,
					Details: map[string]any{
						"actual_server_id":          actual.ServerID,
						"actual_server_create_time": actual.ServerCreateTime,
						"actual_created_at":         actual.CreatedAt,
						"actual_sender":             actual.Sender,
						"before_max_ts":             beforeMaxTS,
						"click_started_ms":          clickStartedMS,
					},
				}
			}
		}
	}
}
