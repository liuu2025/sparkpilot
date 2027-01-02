package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/playwright-community/playwright-go"

	"sparkpilot/server/internal/modules/automation/application"
)

const (
	messageEditorSelector  = `.messageEditorinputArea[contenteditable="true"]`
	editorInputSettleDelay = 100 * time.Millisecond
	editorBreakSettleDelay = 150 * time.Millisecond
)

type messageMarker struct {
	ServerID         string `json:"server_id"`
	Status           string `json:"status"`
	FlightStatus     int    `json:"flight_status"`
	MsgStatus        int    `json:"msg_status"`
	ServerCreateTime string `json:"server_create_time"`
	CreatedAt        string `json:"created_at"`
	Sender           string `json:"sender"`
	Type             int    `json:"type"`
	DisplayName      string `json:"display_name"`
	Content          string `json:"content"`
}

func isNewConfirmedMessage(before, after messageMarker) bool {
	return after.ServerID != "" &&
		after.ServerID != before.ServerID &&
		after.Status == "0" &&
		after.FlightStatus >= 3 &&
		after.ServerCreateTime != "" &&
		after.ServerCreateTime != before.ServerCreateTime
}

func isMessageServerConfirmed(before, after messageMarker, text string) bool {
	return isNewConfirmedMessage(before, after) && messageTextContains(after.Content, text)
}

func (c *Client) SendText(ctx context.Context, targetID, text string) error {
	return c.sendText(ctx, targetID, text, true)
}

func (c *Client) SendTextUnpinned(ctx context.Context, targetID, text string) error {
	return c.sendText(ctx, targetID, text, false)
}

func (c *Client) sendText(ctx context.Context, targetID, text string, requirePinned bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(text) == "" {
		return errors.New("message is empty")
	}
	before, err := c.lastMessageMarker()
	if err != nil {
		return fmt.Errorf("read previous message marker: %w", err)
	}
	editor := c.page.Locator(messageEditorSelector)
	count, err := editor.Count()
	if err != nil || count != 1 {
		return errors.New("unique message editor not found")
	}
	if err = clearMessageEditor(editor); err != nil {
		return fmt.Errorf("clear message editor: %w", err)
	}
	if err = c.inputMessage(ctx, editor, text); err != nil {
		_ = clearMessageEditor(editor)
		return fmt.Errorf("fill message editor: %w", err)
	}
	value, err := readMessageEditor(editor)
	if err != nil || !messageTextEqual(value, text) {
		_ = clearMessageEditor(editor)
		return errors.New("message editor content could not be verified")
	}
	state, err := c.State(ctx)
	if err != nil {
		_ = clearMessageEditor(editor)
		return fmt.Errorf("verify conversation immediately before send: %w", err)
	}
	if state.CurrentID != targetID {
		_ = clearMessageEditor(editor)
		return application.ErrConversationChanged
	}
	if requirePinned {
		pinned := false
		for _, conversation := range state.Conversations {
			if conversation.ID == targetID {
				pinned = conversation.Pinned
				break
			}
		}
		if !pinned {
			_ = clearMessageEditor(editor)
			return application.ErrTargetUnpinned
		}
	}
	if err = editor.Press("Enter"); err != nil {
		_ = clearMessageEditor(editor)
		return &application.SendUnknownError{
			Reason: "submit message failed",
			Details: map[string]any{
				"before_server_id": before.ServerID,
				"submit_error":     err.Error(),
			},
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
			_ = clearMessageEditor(editor)
			return &application.SendUnknownError{
				Reason: "context cancelled while confirming",
				Details: map[string]any{
					"before_server_id":          before.ServerID,
					"after_server_id":           lastAfter.ServerID,
					"after_status":              lastAfter.Status,
					"after_flight_status":       lastAfter.FlightStatus,
					"after_msg_status":          lastAfter.MsgStatus,
					"before_server_create_time": before.ServerCreateTime,
					"after_server_create_time":  lastAfter.ServerCreateTime,
					"content_matched":           messageTextContains(lastAfter.Content, text),
					"marker_error":              lastMarkerErr,
					"waited_ms":                 time.Since(confirmStarted).Milliseconds(),
				},
			}
		case <-deadline.C:
			remaining, readErr := readMessageEditor(editor)
			editorHasText := readErr == nil && messageTextContains(remaining, text)
			if editorHasText {
				_ = clearMessageEditor(editor)
			}
			reason := "confirmation timed out"
			if editorHasText {
				reason = "message remained in editor after submit"
			}
			return &application.SendUnknownError{
				Reason: reason,
				Details: map[string]any{
					"before_server_id":          before.ServerID,
					"after_server_id":           lastAfter.ServerID,
					"after_status":              lastAfter.Status,
					"after_flight_status":       lastAfter.FlightStatus,
					"after_msg_status":          lastAfter.MsgStatus,
					"before_server_create_time": before.ServerCreateTime,
					"after_server_create_time":  lastAfter.ServerCreateTime,
					"server_id_diff":            lastAfter.ServerID != "" && lastAfter.ServerID != before.ServerID,
					"server_create_time_diff":   lastAfter.ServerCreateTime != "" && lastAfter.ServerCreateTime != before.ServerCreateTime,
					"content_matched":           messageTextContains(lastAfter.Content, text),
					"editor_has_text":           editorHasText,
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
			if isMessageServerConfirmed(before, after, text) {
				return nil
			}
		}
	}
}

func (c *Client) inputMessage(ctx context.Context, editor playwright.Locator, text string) error {
	lines := splitMessageLines(text)
	for index, line := range lines {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := focusMessageEditorAtEnd(editor); err != nil {
			return fmt.Errorf("focus line %d: %w", index+1, err)
		}
		if line != "" {
			if err := c.page.Keyboard().InsertText(line); err != nil {
				return fmt.Errorf("input line %d: %w", index+1, err)
			}
		}
		if index == len(lines)-1 {
			continue
		}
		if line != "" {
			if err := waitForEditor(ctx, editorInputSettleDelay); err != nil {
				return err
			}
		}
		if err := focusMessageEditorAtEnd(editor); err != nil {
			return fmt.Errorf("focus line break %d: %w", index+1, err)
		}
		if err := editor.Press("Shift+Enter"); err != nil {
			return fmt.Errorf("input line break %d: %w", index+1, err)
		}
		if err := waitForEditor(ctx, editorBreakSettleDelay); err != nil {
			return err
		}
	}
	return nil
}

func splitMessageLines(value string) []string {
	return strings.Split(normalizeMessageLineEndings(value), "\n")
}

func normalizeMessageLineEndings(value string) string {
	value = strings.ReplaceAll(value, "\r\n", "\n")
	return strings.ReplaceAll(value, "\r", "\n")
}

func normalizeMessageText(value string) string {
	value = normalizeMessageLineEndings(value)
	value = strings.ReplaceAll(value, "\u200b", "")
	value = strings.ReplaceAll(value, "\ufeff", "")
	value = strings.ReplaceAll(value, "\u00a0", " ")
	return strings.TrimSpace(value)
}

func messageTextEqual(actual, expected string) bool {
	return normalizeMessageText(actual) == normalizeMessageText(expected)
}

func messageTextContains(actual, expected string) bool {
	normalizedExpected := normalizeMessageText(expected)
	return normalizedExpected != "" && strings.Contains(normalizeMessageText(actual), normalizedExpected)
}

func readMessageEditor(editor playwright.Locator) (string, error) {
	value, err := editor.Evaluate(`node => node.innerText || node.textContent || ''`, nil)
	if err != nil {
		return "", err
	}
	return fmt.Sprint(value), nil
}

func clearMessageEditor(editor playwright.Locator) error {
	if err := editor.Fill(""); err == nil {
		return nil
	}
	_, err := editor.Evaluate(`node => {
      node.textContent = '';
      node.dispatchEvent(new InputEvent('input', {
        bubbles: true,
        inputType: 'deleteContentBackward'
      }));
    }`, nil)
	return err
}

func focusMessageEditorAtEnd(editor playwright.Locator) error {
	_, err := editor.Evaluate(`node => {
      node.focus();
      const selection = node.ownerDocument.defaultView.getSelection();
      if (!selection) return;
      const range = node.ownerDocument.createRange();
      range.selectNodeContents(node);
      range.collapse(false);
      selection.removeAllRanges();
      selection.addRange(range);
    }`, nil)
	return err
}

func waitForEditor(ctx context.Context, duration time.Duration) error {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (c *Client) lastMessageMarker() (messageMarker, error) {
	value, err := c.page.Evaluate(`async () => {
      const key = Object.keys(window).find(name => name.startsWith('__VMOK_@pc-im/im:'));
      if (!key) throw new Error('im container unavailable');
      const factory = await window[key].get('.');
      const context = factory().Context.getInstance();
      const manager = context?.imSdkService?.conversationManager;
      const currentID = String(context?.store?.conversationStore?.curConversationId || '');
      const conversation = manager?.getAllConversationList?.().find(item => String(item?.id || '') === currentID);
      const message = conversation?.lastMessage;
      const strings = [];
      const visit = (value, depth = 0) => {
        if (depth > 5 || value == null) return;
        if (typeof value === 'string') {
          strings.push(value);
          try { const parsed = JSON.parse(value); if (parsed !== value) visit(parsed, depth + 1); } catch {}
          return;
        }
        if (Array.isArray(value)) { value.forEach(item => visit(item, depth + 1)); return; }
        if (typeof value === 'object') Object.values(value).forEach(item => visit(item, depth + 1));
      };
      visit(message?.content);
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
        server_create_time: String(ext['s:server_message_create_time'] || ''),
        created_at: String(message?.createdAt || ''),
        sender: String(message?.sender || ''),
        type: msgType,
        display_name: displayName,
        content: strings.join('\n')
      };
    }`)
	if err != nil {
		return messageMarker{}, err
	}
	data, err := json.Marshal(value)
	if err != nil {
		return messageMarker{}, err
	}
	var marker messageMarker
	if err = json.Unmarshal(data, &marker); err != nil {
		return messageMarker{}, err
	}
	return marker, nil
}
