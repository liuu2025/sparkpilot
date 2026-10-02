package subscription

import (
	"database/sql"
	"net/http"
	"sparkpilot/server/internal/modules/subscription/adapters/httpapi"
	subscriptionsqlite "sparkpilot/server/internal/modules/subscription/adapters/sqlite"
	"sparkpilot/server/internal/modules/subscription/application"
)

func Register(mux *http.ServeMux, db *sql.DB, owner func(*http.Request) (string, bool)) *application.Service {
	service := application.New(subscriptionsqlite.Repository{DB: db})
	httpapi.Handler{Service: service, Owner: owner}.Register(mux)
	return service
}
