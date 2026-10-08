package subscription

import (
	"database/sql"
	"net/http"
	"sparkpilot/server/internal/modules/subscription/adapters/httpapi"
	subscriptionsqlite "sparkpilot/server/internal/modules/subscription/adapters/sqlite"
	"sparkpilot/server/internal/modules/subscription/application"
)

func Register(mux *http.ServeMux, db *sql.DB, owner func(*http.Request) (string, bool), encodedCodeKey string) (*application.Service, error) {
	key, err := subscriptionsqlite.ParseCodeKey(encodedCodeKey)
	if err != nil {
		return nil, err
	}
	service := application.New(subscriptionsqlite.Repository{DB: db, CodeKey: key})
	httpapi.NewHandler(service, owner).Register(mux)
	return service, nil
}
