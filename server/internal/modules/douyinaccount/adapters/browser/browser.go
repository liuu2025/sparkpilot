package browser

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"github.com/playwright-community/playwright-go"
	"log"
	"net/url"
	"os"
	"sparkpilot/server/internal/modules/douyinaccount/application"
	"sparkpilot/server/internal/modules/douyinaccount/domain"
	"strings"
	"sync"
	"time"
)

const ChatURL = "https://www.douyin.com/chat?isPopup=1"

//go:embed probe.js
var probe string

type Client struct {
	runtime       *playwright.Playwright
	browser       playwright.Browser
	context       playwright.BrowserContext
	page          playwright.Page
	loginRuntime  application.LoginRuntime
	diagnostics   bool
	diagnosticMu  sync.Mutex
	lastObserved  string
	qrMarker      string
	qrImage       []byte
	qrLink        string
	lastQRCapture time.Time
}

const qrCaptureFallbackInterval = 10 * time.Second

func New(runtime application.LoginRuntime) *Client { return &Client{loginRuntime: runtime} }

func (c *Client) Open(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	var err error
	c.runtime, err = playwright.Run()
	if err != nil {
		return err
	}
	environment := map[string]string{}
	for _, entry := range os.Environ() {
		if index := strings.IndexByte(entry, '='); index > 0 {
			environment[entry[:index]] = entry[index+1:]
		}
	}
	if c.loginRuntime.Display != "" {
		environment["DISPLAY"] = c.loginRuntime.Display
	}
	c.browser, err = c.runtime.Chromium.Launch(playwright.BrowserTypeLaunchOptions{Headless: playwright.Bool(false), Args: []string{"--no-sandbox", "--disable-gpu", "--window-size=1365,900"}, Env: environment})
	if err != nil {
		return err
	}
	c.context, err = c.browser.NewContext(playwright.BrowserNewContextOptions{Locale: playwright.String("zh-CN"), TimezoneId: playwright.String("Asia/Shanghai"), Viewport: &playwright.Size{Width: 1365, Height: 800}})
	if err != nil {
		return err
	}
	c.context.SetDefaultTimeout(5000)
	c.page, err = c.context.NewPage()
	if err != nil {
		return err
	}
	c.diagnostics = strings.EqualFold(strings.TrimSpace(os.Getenv("SPARKPILOT_LOGIN_DIAGNOSTICS")), "true")
	if c.diagnostics {
		c.page.OnFrameNavigated(func(frame playwright.Frame) {
			if frame == c.page.MainFrame() {
				c.trace("主页面已导航 path=%s", diagnosticLocation(frame.URL()))
			}
		})
	}
	_, err = c.page.Goto(ChatURL, playwright.PageGotoOptions{WaitUntil: playwright.WaitUntilStateDomcontentloaded, Timeout: playwright.Float(45000)})
	if err == nil {
		c.trace("登录页面已打开 path=%s", diagnosticLocation(c.page.URL()))
	}
	return err
}

func diagnosticLocation(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return "unavailable"
	}
	return parsed.Scheme + "://" + parsed.Host + parsed.EscapedPath()
}

func (c *Client) trace(format string, values ...any) {
	if c.diagnostics {
		log.Printf("抖音登录诊断 "+format, values...)
	}
}

func transientNavigationError(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	for _, fragment := range []string{
		"execution context was destroyed",
		"cannot find context with specified id",
		"most likely because of a navigation",
		"interrupted by another navigation",
	} {
		if strings.Contains(message, fragment) {
			return true
		}
	}
	return false
}

func observe(page playwright.Page) (domain.Observation, error) {
	value, err := page.Evaluate(probe)
	if err != nil {
		return domain.Observation{}, err
	}
	data, err := json.Marshal(value)
	if err != nil {
		return domain.Observation{}, err
	}
	var raw struct {
		Status              domain.Status   `json:"status"`
		Identity            domain.Identity `json:"identity"`
		Message             string          `json:"message"`
		SavePromptVisible   bool            `json:"save_prompt_visible"`
		ChatReady           bool            `json:"chat_ready"`
		ConversationCount   int             `json:"conversation_count"`
		FirstConversationID string          `json:"first_conversation_id"`
		QRMarker            string          `json:"qr_marker"`
	}
	if err = json.Unmarshal(data, &raw); err != nil {
		return domain.Observation{}, err
	}
	result := domain.Observation{
		Status: raw.Status, Identity: raw.Identity, Message: raw.Message,
		SavePromptVisible: raw.SavePromptVisible, ChatReady: raw.ChatReady,
		ConversationCount: raw.ConversationCount, FirstConversationID: raw.FirstConversationID,
		QRMarker: raw.QRMarker,
	}
	return result, nil
}

func (c *Client) Observe(ctx context.Context) (domain.Observation, error) {
	if err := ctx.Err(); err != nil {
		return domain.Observation{}, err
	}
	result, err := observe(c.page)
	if transientNavigationError(err) {
		c.trace("页面跳转中断本次状态读取，继续等待 path=%s err=%v", diagnosticLocation(c.page.URL()), err)
		return domain.Observation{Status: domain.Identifying, Message: "登录页面正在跳转，正在继续确认账号"}, nil
	}
	if err != nil {
		c.trace("读取状态失败 path=%s err=%v", diagnosticLocation(c.page.URL()), err)
		return domain.Observation{}, err
	}
	if result.Status == domain.WaitingQR {
		c.observeQRCode(&result)
	} else {
		c.resetQRCode()
	}
	if c.diagnostics {
		current := string(result.Status) + "|" + result.Message + "|" + result.Identity.UID
		c.diagnosticMu.Lock()
		if current != c.lastObserved {
			c.lastObserved = current
			c.trace("状态变化 status=%s identity_ready=%t path=%s message=%q", result.Status, result.Identity.Ready(), diagnosticLocation(c.page.URL()), result.Message)
		}
		c.diagnosticMu.Unlock()
	}
	return result, nil
}

func (c *Client) observeQRCode(result *domain.Observation) {
	marker := result.QRMarker
	if marker != "" {
		if marker == c.qrMarker && len(c.qrImage) > 0 {
			result.QR = append([]byte(nil), c.qrImage...)
			return
		}
	} else if len(c.qrImage) > 0 && time.Since(c.lastQRCapture) < qrCaptureFallbackInterval {
		result.QR = append([]byte(nil), c.qrImage...)
		return
	}

	image, link, err := captureVisibleQRCode(c.page)
	c.lastQRCapture = time.Now()
	if err != nil {
		result.Message = "抖音官方二维码正在加载"
		c.trace("二维码尚未就绪 reason=%v", err)
		return
	}
	if link == c.qrLink && len(c.qrImage) > 0 {
		c.qrMarker = marker
		result.QR = append([]byte(nil), c.qrImage...)
		return
	}
	c.qrMarker = marker
	c.qrImage = append([]byte(nil), image...)
	c.qrLink = link
	result.QR = append([]byte(nil), c.qrImage...)
}

func (c *Client) resetQRCode() {
	c.qrMarker = ""
	c.qrImage = nil
	c.qrLink = ""
	c.lastQRCapture = time.Time{}
}
func (c *Client) Export(ctx context.Context) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	file, err := os.CreateTemp(c.loginRuntime.TempDir, "sparkpilot-storage-state-*.json")
	if err != nil {
		return nil, err
	}
	path := file.Name()
	if err = file.Close(); err != nil {
		os.Remove(path)
		return nil, err
	}
	defer os.Remove(path)
	if _, err = c.context.StorageState(path); err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}
func (c *Client) Screenshot(ctx context.Context) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.page == nil {
		return nil, errors.New("browser page is unavailable")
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
