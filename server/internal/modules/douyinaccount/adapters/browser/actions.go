package browser

import (
	"context"
	"errors"
	"github.com/playwright-community/playwright-go"
	"regexp"
	"sparkpilot/server/internal/modules/douyinaccount/domain"
)

var smsCode = regexp.MustCompile(`^\d{4,8}$`)

func (c *Client) Act(ctx context.Context, a domain.Action) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// Only use the verification component, never inputs in the chat composer.
	root := c.page.Locator("#uc-second-verify:visible, article[class*='uc_verification_component_layout-']:visible").First()
	if visible, err := root.IsVisible(); err != nil || !visible {
		return errors.New("verification dialog is not visible")
	}
	switch a.Kind {
	case "choose_sms":
		return root.GetByText("接收短信验证码", playwright.LocatorGetByTextOptions{Exact: playwright.Bool(true)}).Click()
	case "submit_sms":
		if !smsCode.MatchString(a.Code) {
			return errors.New("invalid SMS code format")
		}
		input := root.Locator("input:visible").First()
		if err := input.Fill(a.Code); err != nil {
			return err
		}
		return root.GetByText("验证", playwright.LocatorGetByTextOptions{Exact: playwright.Bool(true)}).Click()
	case "resend_sms":
		return root.GetByText("重新发送", playwright.LocatorGetByTextOptions{Exact: playwright.Bool(true)}).Click()
	default:
		return errors.New("unsupported action")
	}
}
