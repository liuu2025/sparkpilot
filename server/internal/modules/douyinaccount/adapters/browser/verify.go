package browser

import (
	"context"
	"github.com/playwright-community/playwright-go"
	"os"
	"sparkpilot/server/internal/modules/douyinaccount/domain"
	"time"
)

func (c *Client) Verify(ctx context.Context, state []byte, expected domain.Identity) error {
	// Do not keep two contexts signed in as the same Douyin account. The site can
	// treat that as a conflicting session and challenge the restored context.
	if c.context != nil {
		if err := c.context.Close(); err != nil {
			return err
		}
		c.context = nil
		c.page = nil
	}
	file, err := os.CreateTemp("", "sparkpilot-restore-*.json")
	if err != nil {
		return err
	}
	path := file.Name()
	defer os.Remove(path)
	if _, err = file.Write(state); err != nil {
		file.Close()
		return err
	}
	if err = file.Close(); err != nil {
		return err
	}
	restored, err := c.browser.NewContext(playwright.BrowserNewContextOptions{StorageStatePath: playwright.String(path), Locale: playwright.String("zh-CN"), TimezoneId: playwright.String("Asia/Shanghai")})
	if err != nil {
		return err
	}
	page, err := restored.NewPage()
	if err != nil {
		_ = restored.Close()
		return err
	}
	c.context = restored
	c.page = page
	_, err = page.Goto(ChatURL, playwright.PageGotoOptions{WaitUntil: playwright.WaitUntilStateDomcontentloaded, Timeout: playwright.Float(remainingTimeoutMilliseconds(ctx))})
	if err != nil {
		return err
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	stable := 0
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
			o, err := observe(page)
			if err != nil {
				return err
			}
			if o.Status == domain.Identifying && o.Identity.Ready() {
				if o.Identity.UID != expected.UID {
					return errIdentity
				}
				stable++
				if stable >= 2 {
					return nil
				}
			} else {
				stable = 0
			}
		}
	}
}

func remainingTimeoutMilliseconds(ctx context.Context) float64 {
	deadline, ok := ctx.Deadline()
	if !ok {
		return 45000
	}
	remaining := time.Until(deadline)
	if remaining <= 0 {
		return 1
	}
	return float64(remaining.Milliseconds())
}
