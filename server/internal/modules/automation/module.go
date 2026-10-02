package automation

import (
	"sparkpilot/server/internal/modules/automation/adapters/browser"
	"sparkpilot/server/internal/modules/automation/application"
)

func BrowserFactory() application.BrowserFactory {
	return func() application.Browser { return browser.New() }
}

func NewCoordinator() *application.Coordinator {
	return application.NewCoordinator()
}
