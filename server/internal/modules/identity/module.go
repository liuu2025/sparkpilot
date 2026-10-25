package identity

import (
	"database/sql"
	"fmt"
	"net/http"
	"path/filepath"
	"sparkpilot/server/internal/modules/identity/adapters/httpapi"
	identityhub "sparkpilot/server/internal/modules/identity/adapters/hub"
	identitysqlite "sparkpilot/server/internal/modules/identity/adapters/sqlite"
	"sparkpilot/server/internal/modules/identity/application"
	"sparkpilot/server/internal/platform/hubsecret"
	"strings"
)

type HubConfig struct {
	BaseURL           string
	Project           string
	Key               string
	LocalTestAccounts string
}

func Register(mux *http.ServeMux, db *sql.DB, dataDir string, recoveryRedirect string, hubConfig ...HubConfig) (httpapi.Handler, error) {
	config := HubConfig{}
	if len(hubConfig) > 0 {
		config = hubConfig[0]
	}
	enabled, err := config.enabled()
	if err != nil {
		return httpapi.Handler{}, err
	}
	repository := identitysqlite.Repository{DB: db}
	if err := repository.ImportLegacy(filepath.Join(dataDir, "identity", "users.json")); err != nil {
		return httpapi.Handler{}, err
	}
	service, err := application.New(repository)
	if err != nil {
		return httpapi.Handler{}, err
	}
	var wechat httpapi.WechatVerification
	if enabled {
		client := identityhub.Client{BaseURL: config.BaseURL, Project: config.Project, Key: config.Key}
		box, err := hubsecret.Open(filepath.Join(dataDir, "identity", "hub-recovery.key"))
		if err != nil {
			return httpapi.Handler{}, err
		}
		wechat = &application.DurableWechatService{Hub: client, Store: identitysqlite.LoginStore{DB: db, Box: box}, Identity: service, Project: config.Project}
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

func (config HubConfig) enabled() (bool, error) {
	fields := []struct{ name, value string }{
		{"SPARKPILOT_VERIFICATION_HUB_URL", config.BaseURL},
		{"SPARKPILOT_VERIFICATION_HUB_PROJECT", config.Project},
		{"SPARKPILOT_VERIFICATION_HUB_KEY", config.Key},
	}
	missing := []string{}
	for _, field := range fields {
		if strings.TrimSpace(field.value) == "" {
			missing = append(missing, field.name)
		}
	}
	if len(missing) == len(fields) {
		return false, nil
	}
	if len(missing) != 0 {
		return false, fmt.Errorf("微信公众号中枢配置不完整，缺少：%s", strings.Join(missing, ", "))
	}
	return true, nil
}
