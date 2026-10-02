package browser

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"github.com/playwright-community/playwright-go"
	"os"
	"sparkpilot/server/internal/modules/automation/application"
	"sparkpilot/server/internal/modules/automation/domain"
	"strings"
	"time"
)

const chatURL = "https://www.douyin.com/chat?isPopup=1"

//go:embed state.js
var stateScript string

//go:embed credential.js
var credentialScript string

type Client struct {
	runtime      *playwright.Playwright
	browser      playwright.Browser
	context      playwright.BrowserContext
	page         playwright.Page
	expectedUID  string
	gotoStarted  time.Time
	diagnostics  map[string]any
	readyTimeout time.Duration
}

func New() *Client { return &Client{} }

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
	c.expectedUID = expectedUID
	c.readyTimeout = configuredPageReadyTimeout()
	c.diagnostics["browser_launch_elapsed_ms"] = time.Since(browserStarted).Milliseconds()
	c.gotoStarted = time.Now()
	_, err = c.page.Goto(chatURL, playwright.PageGotoOptions{WaitUntil: playwright.WaitUntilStateDomcontentloaded, Timeout: playwright.Float(float64(c.readyTimeout.Milliseconds()))})
	c.diagnostics["navigation_elapsed_ms"] = time.Since(c.gotoStarted).Milliseconds()
	if err != nil {
		c.diagnostics["navigation_error"] = err.Error()
		return c.initializationError("navigation_timeout", "打开抖音聊天页超时", true)
	}
	return nil
}

func (c *Client) WaitReady(ctx context.Context) (domain.PageState, error) {
	remaining := c.readyTimeout - time.Since(c.gotoStarted)
	if remaining <= 0 {
		return domain.PageState{}, c.timeoutError()
	}
	deadline := time.NewTimer(remaining)
	defer deadline.Stop()
	ticker := time.NewTicker(750 * time.Millisecond)
	defer ticker.Stop()
	lastCount, stable, uidStable, loginStable := -1, 0, 0, 0
	for {
		select {
		case <-ctx.Done():
			return domain.PageState{}, ctx.Err()
		case <-deadline.C:
			return domain.PageState{}, c.timeoutError()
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
						return domain.PageState{}, c.initializationError("credential_account_mismatch", "当前登录账号与平台绑定的抖音号不一致", false)
					}
				} else {
					uidStable = 0
					if observation.VerificationVisible || observation.CaptchaVisible {
						return domain.PageState{}, c.initializationError("security_verification_required", "抖音要求安全验证，暂时无法确认凭证是否有效", false)
					}
					if observation.LoginPanelVisible {
						loginStable++
						if loginStable >= 3 {
							return domain.PageState{}, c.initializationError("credential_invalid", "登录凭证已失效，请重新登录", false)
						}
					} else {
						loginStable = 0
					}
				}
			}
			state, err := c.State(ctx)
			if err != nil {
				stable = 0
				c.diagnostics["last_state_error"] = err.Error()
				continue
			}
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
				stable = 0
				continue
			}
			if !state.Loading && len(state.Conversations) > 0 && len(state.Conversations) == lastCount {
				stable++
			} else {
				stable = 0
			}
			lastCount = len(state.Conversations)
			if stable >= 3 {
				c.diagnostics["page_ready_elapsed_ms"] = time.Since(c.gotoStarted).Milliseconds()
				return state, nil
			}
		}
	}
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
	return c.page.Screenshot(playwright.PageScreenshotOptions{Type: playwright.ScreenshotTypePng, FullPage: playwright.Bool(false)})
}

func (c *Client) Close() {
	if c.browser != nil {
		_ = c.browser.Close()
	}
	if c.runtime != nil {
		_ = c.runtime.Stop()
	}
}
