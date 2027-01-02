package douyinaccount

import (
	"database/sql"
	"net/http"
	"path/filepath"
	automationapp "sparkpilot/server/internal/modules/automation/application"
	"sparkpilot/server/internal/modules/douyinaccount/adapters/browser"
	"sparkpilot/server/internal/modules/douyinaccount/adapters/httpapi"
	"sparkpilot/server/internal/modules/douyinaccount/adapters/loginruntime"
	douyinsqlite "sparkpilot/server/internal/modules/douyinaccount/adapters/sqlite"
	"sparkpilot/server/internal/modules/douyinaccount/application"
	"time"
)

type LoginOptions struct {
	RemoteBaseURL string
	MaxConcurrent int
	LoginTimeout  time.Duration
}

func Register(mux *http.ServeMux, db *sql.DB, dataDir, sharedDir string, loginOptions LoginOptions, owner func(*http.Request) (string, bool), admin func(*http.Request) (string, bool), automationFactory automationapp.BrowserFactory, coordinator *automationapp.Coordinator, screenshots application.ScreenshotStore, transferEffect func(*sql.Tx, string, string, string, time.Time) error) (*application.Service, *application.AccountService, *application.CredentialService, error) {
	repository := douyinsqlite.Repository{DB: db, SharedDir: sharedDir, LegacyDir: filepath.Join(dataDir, "accounts"), TransferEffect: transferEffect}
	if err := repository.ImportLegacy(); err != nil {
		return nil, nil, nil, err
	}
	runtimes := loginruntime.New(loginruntime.Config{DataDir: dataDir, PublicBaseURL: loginOptions.RemoteBaseURL, MaxConcurrent: loginOptions.MaxConcurrent})
	service := application.New(func(runtime application.LoginRuntime) application.Browser { return browser.New(runtime) }, runtimes, repository, application.Config{MaxConcurrent: loginOptions.MaxConcurrent, LoginTimeout: loginOptions.LoginTimeout}, screenshots)
	accounts := application.NewAccountService(repository)
	credentials := application.NewCredentialService(automationFactory, coordinator, repository, screenshots)
	httpapi.Handler{Service: service, Accounts: accounts, Credentials: credentials, Owner: owner, Admin: admin}.Register(mux)
	return service, accounts, credentials, nil
}
