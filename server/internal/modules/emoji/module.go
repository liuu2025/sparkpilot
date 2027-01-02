package emoji

import (
	"database/sql"
	"net/http"
	"path/filepath"
	automationapp "sparkpilot/server/internal/modules/automation/application"
	"sparkpilot/server/internal/modules/emoji/adapters/httpapi"
	emojisqlite "sparkpilot/server/internal/modules/emoji/adapters/sqlite"
	"sparkpilot/server/internal/modules/emoji/application"
)

func Register(
	mux *http.ServeMux,
	db *sql.DB,
	dataDir string,
	owner func(*http.Request) (string, bool),
	admin func(*http.Request) (string, bool),
	factory automationapp.BrowserFactory,
	coordinator *automationapp.Coordinator,
	credentials application.CredentialProvider,
) *application.Service {
	repo := emojisqlite.Repository{DB: db}
	service := application.New(repo, factory, coordinator, credentials, filepath.Join(dataDir, "official-emojis"))
	httpapi.Handler{Service: service, Owner: owner, Admin: admin}.Register(mux)
	return service
}
