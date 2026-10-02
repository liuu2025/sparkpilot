package adminops

import (
	"database/sql"
	"net/http"
	"sparkpilot/server/internal/modules/adminops/adapters/httpapi"
	adminsqlite "sparkpilot/server/internal/modules/adminops/adapters/sqlite"
	"sparkpilot/server/internal/modules/adminops/application"
)

func Register(mux *http.ServeMux, db *sql.DB, admin func(*http.Request) (string, bool)) {
	service := application.New(adminsqlite.Repository{DB: db})
	httpapi.Handler{Service: service, Admin: admin}.Register(mux)
}
