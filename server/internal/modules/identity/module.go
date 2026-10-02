package identity

import (
	"database/sql"
	"net/http"
	"path/filepath"
	"sparkpilot/server/internal/modules/identity/adapters/httpapi"
	identityhub "sparkpilot/server/internal/modules/identity/adapters/hub"
	identitysqlite "sparkpilot/server/internal/modules/identity/adapters/sqlite"
	"sparkpilot/server/internal/modules/identity/application"
)

type HubConfig struct {
	BaseURL string
	Project string
	Key     string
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
	if len(hubConfig) > 0 && hubConfig[0].BaseURL != "" && hubConfig[0].Project != "" && hubConfig[0].Key != "" {
		client := identityhub.Client{BaseURL: hubConfig[0].BaseURL, Project: hubConfig[0].Project, Key: hubConfig[0].Key}
		wechat = application.NewWechatService(client, service)
	}
	handler := httpapi.Handler{Service: service, Wechat: wechat, RecoveryRedirect: recoveryRedirect}
	handler.Register(mux)
	return handler, nil
}
