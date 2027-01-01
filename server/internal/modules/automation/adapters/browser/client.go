package browser

import (
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"os"
	"sparkpilot/server/internal/modules/automation/application"
	"sparkpilot/server/internal/modules/automation/domain"
	"strings"
	"sync"
	"time"

	"github.com/playwright-community/playwright-go"
)

const chatURL = "https://www.douyin.com/chat?isPopup=1"

//go:embed state.js
var stateScript string

//go:embed names.js
var namesScript string

//go:embed credential.js
var credentialScript string

const defaultSnapshotSyncTimeout = 150 * time.Second

type Client struct {
	runtime      *playwright.Playwright
	browser      playwright.Browser
	context      playwright.BrowserContext
	page         playwright.Page
	expectedUID  string
	gotoStarted  time.Time
	diagnostics  map[string]any
	readyTimeout time.Duration
	navTimeout   time.Duration

	netMu       sync.Mutex
	inFlight    int
	lastBatchAt time.Time
}

func New() *Client { return &Client{} }

func isBatchSyncURL(url string) bool {
	return strings.Contains(url, "/v1/message/get_message_by_init") ||
		strings.Contains(url, "/v2/conversation/get_info_list")
}

func (c *Client) Open(ctx context.Context, storageState []byte, expectedUID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	file, err := os.CreateTemp("", "sparkpilot-automation-state-*.json")
	if err != nil {
		return err
	}
	path := file.Name()
	defer os.Remove(path)
	if _, err = file.Write(storageState); err != nil {
		file.Close()
		return err
	}
	if err = file.Close(); err != nil {
		return err
	}
	c.diagnostics = map[string]any{
		"observed_uid_present": false, "uid_matches": false,
		"sdk_container_available": false, "conversation_manager_available": false,
		"conversation_store_available": false, "loading": true,
		"conversation_count": 0, "sorted_count": 0, "pinned_count": 0,
		"skeleton_visible": false, "last_state_error": "",
	}
	c.netMu.Lock()
	c.inFlight = 0
	c.lastBatchAt = time.Time{}
	c.netMu.Unlock()

	browserStarted := time.Now()
	c.runtime, err = playwright.Run()
	if err != nil {
		return err
	}
	c.browser, err = c.runtime.Chromium.Launch(playwright.BrowserTypeLaunchOptions{
		Headless: playwright.Bool(false), Timeout: playwright.Float(30000),
		Args: []string{"--no-sandbox", "--disable-gpu", "--window-size=1365,900"},
	})
	if err != nil {
		return err
	}
	c.context, err = c.browser.NewContext(playwright.BrowserNewContextOptions{
		StorageStatePath: playwright.String(path), Locale: playwright.String("zh-CN"),
		TimezoneId: playwright.String("Asia/Shanghai"), Viewport: &playwright.Size{Width: 1365, Height: 800},
	})
	if err != nil {
		return err
	}
	c.context.SetDefaultTimeout(5000)
	c.page, err = c.context.NewPage()
	if err != nil {
		return err
	}
	c.attachBatchSyncListeners()
	c.expectedUID = expectedUID
	c.readyTimeout = configuredPageReadyTimeout()
	c.navTimeout = configuredNavigationTimeout(c.readyTimeout)
	c.diagnostics["browser_launch_elapsed_ms"] = time.Since(browserStarted).Milliseconds()
	c.gotoStarted = time.Now()
	_, err = c.page.Goto(chatURL, playwright.PageGotoOptions{
		WaitUntil: playwright.WaitUntilStateCommit,
		Timeout:   playwright.Float(float64(c.navTimeout.Milliseconds())),
	})
	c.diagnostics["navigation_elapsed_ms"] = time.Since(c.gotoStarted).Milliseconds()
	if err != nil {
		c.diagnostics["navigation_error"] = err.Error()
		return c.initializationError("navigation_timeout", "打开抖音聊天页超时", true)
	}
	return nil
}

func (c *Client) attachBatchSyncListeners() {
	if c.page == nil {
		return
	}
	c.page.OnRequest(func(req playwright.Request) {
		if !isBatchSyncURL(req.URL()) {
			return
		}
		c.netMu.Lock()
		c.inFlight++
		c.netMu.Unlock()
	})
	finish := func(req playwright.Request) {
		if !isBatchSyncURL(req.URL()) {
			return
		}
		c.netMu.Lock()
		if c.inFlight > 0 {
			c.inFlight--
		}
		c.lastBatchAt = time.Now()
		c.netMu.Unlock()
	}
	c.page.OnRequestFinished(finish)
	c.page.OnRequestFailed(finish)
}

func (c *Client) batchSyncStatus() (int, time.Time) {
	c.netMu.Lock()
	defer c.netMu.Unlock()
	return c.inFlight, c.lastBatchAt
}

// WaitReady waits until the full conversation list converges (pure wait, zero scrolling).
func (c *Client) WaitReady(ctx context.Context) (domain.PageState, error) {
	state, _, err := c.waitForSync(ctx, nil, true, c.readyTimeout, nil)
	return state, err
}

// WaitForTargets returns as soon as every requested conversation ID is loaded
// into the IM SDK, or when full batch sync completes.
func (c *Client) WaitForTargets(ctx context.Context, targetIDs []string, onProgress func(domain.PageState)) (domain.PageState, bool, error) {
	return c.waitForSync(ctx, targetIDs, false, c.readyTimeout, onProgress)
}

// SyncFullSnapshot waits for all conversation batches to converge and resolves
// uncached direct-friend remarks/nicknames via the SDK async API without scrolling.
func (c *Client) SyncFullSnapshot(ctx context.Context, onProgress func(domain.PageState)) (domain.PageState, bool, error) {
	timeout := c.readyTimeout
	if timeout < defaultSnapshotSyncTimeout {
		timeout = defaultSnapshotSyncTimeout
	}
	state, syncComplete, err := c.waitForSync(ctx, nil, false, timeout, onProgress)
	if err != nil {
		return state, false, err
	}
	if err = c.resolveDirectFriendNames(ctx, &state); err != nil {
		return state, syncComplete, err
	}
	return state, syncComplete, nil
}

func (c *Client) waitForSync(ctx context.Context, targetIDs []string, requirePinnedSorted bool, timeout time.Duration, onProgress func(domain.PageState)) (domain.PageState, bool, error) {
	remaining := timeout - time.Since(c.gotoStarted)
	if remaining <= 0 {
		return domain.PageState{}, false, c.timeoutError()
	}
	deadline := time.NewTimer(remaining)
	defer deadline.Stop()
	ticker := time.NewTicker(750 * time.Millisecond)
	defer ticker.Stop()

	var tracker syncConvergenceTracker
	uidStable, loginStable := 0, 0
	lastReportedConv, lastReportedSort := -1, -1
	var lastState domain.PageState
	hasValidState := false

	for {
		select {
		case <-ctx.Done():
			return domain.PageState{}, false, ctx.Err()
		case <-deadline.C:
			// For targeted waits, allow continuing if UID matches and at least some conversations loaded,
			// explicitly reporting syncComplete=false so missing targets can be distinguished cleanly.
			if len(targetIDs) > 0 && hasValidState && lastState.AccountUID == c.expectedUID && len(lastState.Conversations) > 0 {
				c.diagnostics["page_ready_elapsed_ms"] = time.Since(c.gotoStarted).Milliseconds()
				c.diagnostics["sync_complete"] = false
				return lastState, false, nil
			}
			return domain.PageState{}, false, c.timeoutError()
		case <-ticker.C:
			observation, observationErr := c.InspectCredential(ctx)
			if observationErr == nil {
				c.diagnostics["skeleton_visible"] = observation.SkeletonVisible
				c.diagnostics["observed_uid_present"] = observation.UID != ""
				if observation.UID != "" {
					uidStable++
					loginStable = 0
					matches := observation.UID == c.expectedUID
					c.diagnostics["uid_matches"] = matches
					if matches {
						if _, exists := c.diagnostics["credential_elapsed_ms"]; !exists {
							c.diagnostics["credential_elapsed_ms"] = time.Since(c.gotoStarted).Milliseconds()
						}
					} else if uidStable >= 2 {
						return domain.PageState{}, false, c.initializationError("credential_account_mismatch", "当前登录账号与平台绑定的抖音号不一致", false)
					}
				} else {
					uidStable = 0
					if observation.VerificationVisible || observation.CaptchaVisible {
						return domain.PageState{}, false, c.initializationError("security_verification_required", "抖音要求安全验证，暂时无法确认凭证是否有效", false)
					}
					if observation.LoginPanelVisible {
						loginStable++
						if loginStable >= 3 {
							return domain.PageState{}, false, c.initializationError("credential_invalid", "登录凭证已失效，请重新登录", false)
						}
					} else {
						loginStable = 0
					}
				}
			}
			state, err := c.State(ctx)
			if err != nil {
				c.diagnostics["last_state_error"] = err.Error()
				continue
			}
			// Clear stale transient errors once the IM SDK state reads cleanly.
			c.diagnostics["last_state_error"] = ""
			c.diagnostics["sdk_container_available"] = true
			c.diagnostics["conversation_manager_available"] = true
			c.diagnostics["conversation_store_available"] = true
			c.diagnostics["loading"] = state.Loading
			c.diagnostics["conversation_count"] = len(state.Conversations)
			c.diagnostics["sorted_count"] = len(state.SortedIDs)
			pinned := 0
			for _, conversation := range state.Conversations {
				if conversation.Pinned {
					pinned++
				}
			}
			c.diagnostics["pinned_count"] = pinned
			if state.AccountUID != "" {
				c.diagnostics["observed_uid_present"] = true
				c.diagnostics["uid_matches"] = state.AccountUID == c.expectedUID
				if state.AccountUID == c.expectedUID {
					if _, exists := c.diagnostics["credential_elapsed_ms"]; !exists {
						c.diagnostics["credential_elapsed_ms"] = time.Since(c.gotoStarted).Milliseconds()
					}
				}
			}
			if state.AccountUID == "" || state.AccountUID != c.expectedUID {
				continue
			}
			lastState = state
			hasValidState = true
			if onProgress != nil && (len(state.Conversations) != lastReportedConv || len(state.SortedIDs) != lastReportedSort) {
				lastReportedConv = len(state.Conversations)
				lastReportedSort = len(state.SortedIDs)
				onProgress(state)
			}
			if len(targetIDs) > 0 && allTargetsPresent(state, targetIDs) {
				c.diagnostics["page_ready_elapsed_ms"] = time.Since(c.gotoStarted).Milliseconds()
				c.diagnostics["sync_complete"] = false
				c.diagnostics["targeted_wait_satisfied"] = true
				return state, false, nil
			}
			inFlight, lastNetAt := c.batchSyncStatus()
			c.diagnostics["in_flight_requests"] = inFlight
			if tracker.observe(state, inFlight, lastNetAt, time.Now(), requirePinnedSorted) {
				c.diagnostics["page_ready_elapsed_ms"] = time.Since(c.gotoStarted).Milliseconds()
				c.diagnostics["sync_complete"] = true
				return state, true, nil
			}
		}
	}
}

func (c *Client) resolveDirectFriendNames(ctx context.Context, state *domain.PageState) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	sorted := make(map[string]struct{}, len(state.SortedIDs))
	for _, id := range state.SortedIDs {
		sorted[id] = struct{}{}
	}
	secUIDSet := make(map[string]struct{})
	secUIDs := make([]string, 0)
	for _, conv := range state.Conversations {
		if conv.Type != 1 || conv.Name != "" || conv.SecUID == "" {
			continue
		}
		if _, ok := sorted[conv.ID]; !ok {
			continue
		}
		if _, seen := secUIDSet[conv.SecUID]; seen {
			continue
		}
		secUIDSet[conv.SecUID] = struct{}{}
		secUIDs = append(secUIDs, conv.SecUID)
	}
	if len(secUIDs) == 0 {
		return nil
	}
	value, err := c.page.Evaluate(namesScript, secUIDs)
	if err != nil {
		return nil
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	var resolved map[string]string
	if err = json.Unmarshal(raw, &resolved); err != nil {
		return nil
	}
	for index := range state.Conversations {
		conv := &state.Conversations[index]
		if conv.Name == "" && conv.SecUID != "" {
			if name := strings.TrimSpace(resolved[conv.SecUID]); name != "" {
				conv.Name = name
			}
		}
	}
	return nil
}

func (c *Client) InitializationDiagnostics() map[string]any {
	result := make(map[string]any, len(c.diagnostics)+3)
	for key, value := range c.diagnostics {
		result[key] = value
	}
	if !c.gotoStarted.IsZero() {
		pageReadyElapsed := time.Since(c.gotoStarted).Milliseconds()
		result["page_ready_elapsed_ms"] = pageReadyElapsed
		if credentialElapsed, ok := result["credential_elapsed_ms"].(int64); ok && pageReadyElapsed >= credentialElapsed {
			result["sync_elapsed_ms"] = pageReadyElapsed - credentialElapsed
		}
	}
	result["browser_connected"] = c.browser != nil && c.browser.IsConnected()
	if c.page != nil {
		result["page_url"] = c.page.URL()
	}
	return result
}

func (c *Client) timeoutError() error {
	code, message := "conversation_sync_timeout", "等待聊天会话同步超时"
	lastError, _ := c.diagnostics["last_state_error"].(string)
	conversationCount, _ := c.diagnostics["conversation_count"].(int)
	if strings.Contains(lastError, "im_container_unavailable") {
		code, message = "im_container_unavailable", "抖音聊天组件未能加载"
	} else if strings.Contains(lastError, "im_context_unavailable") {
		code, message = "im_context_unavailable", "抖音聊天上下文未能初始化"
	} else if conversationCount == 0 {
		code, message = "conversation_list_empty", "抖音聊天会话列表未能加载"
	}
	return c.initializationError(code, message, true)
}

func (c *Client) initializationError(code, message string, retryable bool) error {
	return &application.InitializationError{Code: code, Message: message, Retryable: retryable, Details: c.InitializationDiagnostics()}
}

func (c *Client) State(ctx context.Context) (domain.PageState, error) {
	if err := ctx.Err(); err != nil {
		return domain.PageState{}, err
	}
	if c.page == nil {
		return domain.PageState{}, errors.New("chat page unavailable")
	}
	value, err := c.page.Evaluate(stateScript)
	if err != nil {
		return domain.PageState{}, err
	}
	data, err := json.Marshal(value)
	if err != nil {
		return domain.PageState{}, err
	}
	var result struct {
		domain.PageState
		Error string `json:"error"`
	}
	if err = json.Unmarshal(data, &result); err != nil {
		return domain.PageState{}, err
	}
	if result.Error != "" {
		return domain.PageState{}, errors.New(result.Error)
	}
	return result.PageState, nil
}

func (c *Client) InspectCredential(ctx context.Context) (domain.CredentialObservation, error) {
	if err := ctx.Err(); err != nil {
		return domain.CredentialObservation{}, err
	}
	if c.page == nil {
		return domain.CredentialObservation{}, errors.New("chat page unavailable")
	}
	value, err := c.page.Evaluate(credentialScript)
	if err != nil {
		return domain.CredentialObservation{}, err
	}
	data, err := json.Marshal(value)
	if err != nil {
		return domain.CredentialObservation{}, err
	}
	var observation domain.CredentialObservation
	err = json.Unmarshal(data, &observation)
	return observation, err
}

func (c *Client) Screenshot(ctx context.Context) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.page == nil {
		return nil, errors.New("chat page unavailable")
	}
	if c.context != nil {
		data, err := c.captureScreenshotCDP(ctx)
		if err == nil {
			return data, nil
		}
		log.Printf("screenshot cdp failed, falling back to playwright: %v", err)
	}
	return c.page.Screenshot(playwright.PageScreenshotOptions{
		Type:     playwright.ScreenshotTypeJpeg,
		Quality:  playwright.Int(75),
		FullPage: playwright.Bool(false),
		Timeout:  playwright.Float(4000),
	})
}

func (c *Client) captureScreenshotCDP(ctx context.Context) ([]byte, error) {
	cdp, err := c.context.NewCDPSession(c.page)
	if err != nil {
		return nil, err
	}
	defer func() { _ = cdp.Detach() }()
	type result struct {
		data []byte
		err  error
	}
	ch := make(chan result, 1)
	go func() {
		raw, sendErr := cdp.Send("Page.captureScreenshot", map[string]any{
			"format":      "jpeg",
			"quality":     75,
			"fromSurface": true,
		})
		if sendErr != nil {
			ch <- result{err: sendErr}
			return
		}
		payload, ok := raw.(map[string]any)
		if !ok {
			ch <- result{err: errors.New("unexpected CDP screenshot response")}
			return
		}
		encoded, _ := payload["data"].(string)
		if encoded == "" {
			ch <- result{err: errors.New("empty CDP screenshot data")}
			return
		}
		decoded, decodeErr := base64.StdEncoding.DecodeString(encoded)
		ch <- result{data: decoded, err: decodeErr}
	}()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case res := <-ch:
		return res.data, res.err
	}
}

func (c *Client) Close() {
	if c.browser != nil {
		_ = c.browser.Close()
	}
	if c.runtime != nil {
		_ = c.runtime.Stop()
	}
}
