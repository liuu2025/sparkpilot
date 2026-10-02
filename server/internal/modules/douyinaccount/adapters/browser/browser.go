package browser

import (
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/playwright-community/playwright-go"
	"os"
	"sparkpilot/server/internal/modules/douyinaccount/application"
	"sparkpilot/server/internal/modules/douyinaccount/domain"
	"strings"
)

const LoginURL = "https://www.douyin.com/jingxuan"
const ChatURL = "https://www.douyin.com/chat?isPopup=1"

//go:embed probe.js
var probe string

type Client struct {
	runtime      *playwright.Playwright
	browser      playwright.Browser
	context      playwright.BrowserContext
	page         playwright.Page
	loginRuntime application.LoginRuntime
}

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
	_, err = c.page.Goto(LoginURL, playwright.PageGotoOptions{WaitUntil: playwright.WaitUntilStateDomcontentloaded, Timeout: playwright.Float(45000)})
	return err
}

func (c *Client) OpenIdentity(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := c.page.Goto(ChatURL, playwright.PageGotoOptions{WaitUntil: playwright.WaitUntilStateDomcontentloaded, Timeout: playwright.Float(45000)})
	return err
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
		Status   domain.Status   `json:"status"`
		Identity domain.Identity `json:"identity"`
		QR       string          `json:"qr"`
		Message  string          `json:"message"`
	}
	if err = json.Unmarshal(data, &raw); err != nil {
		return domain.Observation{}, err
	}
	result := domain.Observation{Status: raw.Status, Identity: raw.Identity, Message: raw.Message}
	if strings.HasPrefix(raw.QR, "data:image/png;base64,") {
		result.QR, err = base64.StdEncoding.DecodeString(strings.TrimPrefix(raw.QR, "data:image/png;base64,"))
	}
	return result, err
}

func (c *Client) Observe(ctx context.Context) (domain.Observation, error) {
	if err := ctx.Err(); err != nil {
		return domain.Observation{}, err
	}
	return observe(c.page)
}
func (c *Client) Export(ctx context.Context) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	state, err := c.context.StorageState()
	if err != nil {
		return nil, err
	}
	return json.Marshal(state)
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

var errIdentity = errors.New("restored login identity could not be confirmed")
