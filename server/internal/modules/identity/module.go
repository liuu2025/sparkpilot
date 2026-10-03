package identity

import (
	"database/sql"
	"net/http"
	"path/filepath"
	"sparkpilot/server/internal/modules/identity/adapters/httpapi"
	identityhub "sparkpilot/server/internal/modules/identity/adapters/hub"
	identitysqlite "sparkpilot/server/internal/modules/identity/adapters/sqlite"
	"sparkpilot/server/internal/modules/identity/application"
	"strings"
)

type HubConfig struct {
	BaseURL           string
	Project           string
	Key               string
	LocalTestAccounts string
}

func Register(mux *http.ServeMux, db *sql.DB, dataDir string, recoveryRedirect string, hubConfig ...HubConfig) (httpapi.Handler, error) {
	repository := identitysqlite.Repository{DB: db}
	if err := repository.ImportLegacy(filepath.Join(dataDir, "identity", "users.json")); err != nil {
		return httpapi.Handler{}, err
	}
	service, err := application.New(repository)
	if err != nil {
		return httpapi.Handler{}, err
	}
	var wechat *application.WechatService
	config := HubConfig{}
	if len(hubConfig) > 0 {
		config = hubConfig[0]
	}
	if config.BaseURL != "" && config.Project != "" && config.Key != "" {
		client := identityhub.Client{BaseURL: config.BaseURL, Project: config.Project, Key: config.Key}
		wechat = application.NewWechatService(client, service)
	}
	localAccounts := map[string]bool{}
	for _, account := range strings.Split(config.LocalTestAccounts, ",") {
		if account = strings.TrimSpace(account); account != "" {
			localAccounts[account] = true
		}
	}
	handler := httpapi.Handler{Service: service, Wechat: wechat, RecoveryRedirect: recoveryRedirect, LocalTestAccounts: localAccounts}
	handler.Register(mux)
	return handler, nil
}
