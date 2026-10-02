package httpapi

import (
	"encoding/json"
	"net/http"
	"sparkpilot/server/internal/modules/adminops/application"
	"sparkpilot/server/internal/modules/adminops/domain"
	"strconv"
	"time"
)

type Handler struct {
	Service *application.Service
	Admin   func(*http.Request) (string, bool)
}

func (h Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/admin/audit-log", h.guard(h.list))
}

func (h Handler) list(w http.ResponseWriter, r *http.Request) {
	filter := domain.AuditFilter{
		ActorAccount: r.URL.Query().Get("actor_account"), TargetAccount: r.URL.Query().Get("target_account"),
		Action: r.URL.Query().Get("action"), Limit: parseInt(r.URL.Query().Get("limit"), 20), Offset: parseInt(r.URL.Query().Get("offset"), 0),
	}
	var err error
	if value := r.URL.Query().Get("created_from"); value != "" {
		filter.CreatedFrom, err = parseTime(value)
	}
	if err == nil {
		if value := r.URL.Query().Get("created_to"); value != "" {
			filter.CreatedTo, err = parseTime(value)
		}
	}
	if err != nil || filter.Limit < 1 || filter.Limit > 100 || filter.Offset < 0 {
		write(w, http.StatusBadRequest, map[string]string{"error": "invalid audit filter"})
		return
	}
	adminID, _ := h.Admin(r)
	page, err := h.Service.List(adminID, filter)
	if err != nil {
		write(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}
	write(w, http.StatusOK, page)
}

func (h Handler) guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h.Admin == nil {
			write(w, http.StatusForbidden, map[string]string{"error": "需要管理员权限"})
			return
		}
		if _, ok := h.Admin(r); !ok {
			write(w, http.StatusForbidden, map[string]string{"error": "需要管理员权限"})
			return
		}
		next(w, r)
	}
}

func write(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func parseInt(value string, fallback int) int {
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return -1
	}
	return parsed
}

func parseTime(value string) (*time.Time, error) {
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}
