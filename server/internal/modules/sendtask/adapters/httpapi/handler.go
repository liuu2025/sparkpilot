package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"sparkpilot/server/internal/modules/sendtask/application"
	"sparkpilot/server/internal/modules/sendtask/domain"
	"strconv"
)

type Handler struct {
	Service *application.Service
	Owner   func(*http.Request) (string, bool)
	Admin   func(*http.Request) (string, bool)
}

func (h Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/automation/dry-runs", h.guard(h.startDryRun))
	mux.HandleFunc("GET /api/v1/automation/runs/{id}", h.guard(h.getRun))
	mux.HandleFunc("GET /api/v1/automation/runs", h.guard(h.reportList(false)))
	mux.HandleFunc("GET /api/v1/automation/runs/summary", h.guard(h.reportSummary(false)))
	mux.HandleFunc("GET /api/v1/automation/runs/{id}/targets", h.guard(h.reportTargets(false)))
	mux.HandleFunc("GET /api/v1/admin/automation/runs", h.adminGuard(h.reportList(true)))
	mux.HandleFunc("GET /api/v1/admin/automation/runs/summary", h.adminGuard(h.reportSummary(true)))
	mux.HandleFunc("GET /api/v1/admin/automation/runs/{id}/targets", h.adminGuard(h.reportTargets(true)))
	mux.HandleFunc("GET /api/v1/admin/automation/runs/{id}", h.adminGuard(h.getAll))
}

func (h Handler) adminGuard(next http.HandlerFunc) http.HandlerFunc {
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

func (h Handler) startDryRun(w http.ResponseWriter, r *http.Request) {
	var input struct {
		DouyinUID string `json:"douyin_uid"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || input.DouyinUID == "" {
		write(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	owner, _ := h.Owner(r)
	run, err := h.Service.StartDryRun(owner, input.DouyinUID)
	if err != nil {
		switch {
		case errors.Is(err, application.ErrAccountNotFound):
			write(w, http.StatusNotFound, map[string]string{"error": "抖音账号不存在或不属于当前平台账号"})
		case errors.Is(err, application.ErrCredentialInvalid), errors.Is(err, application.ErrCredentialMismatch), errors.Is(err, application.ErrCredentialChecking):
			write(w, http.StatusConflict, map[string]string{"error": err.Error()})
		case errors.Is(err, application.ErrRunAlreadyActive):
			write(w, http.StatusConflict, map[string]string{"error": "该抖音号已有只读检查正在运行"})
		default:
			write(w, http.StatusInternalServerError, map[string]string{"error": "无法创建只读检查"})
		}
		return
	}
	write(w, http.StatusCreated, run)
}

func (h Handler) getRun(w http.ResponseWriter, r *http.Request) {
	owner, _ := h.Owner(r)
	run, err := h.Service.Get(owner, r.PathValue("id"))
	if err != nil {
		write(w, http.StatusNotFound, map[string]string{"error": "automation run not found"})
		return
	}
	if r.URL.Query().Get("include_targets") == "false" {
		run.Targets = []domain.Target{}
	}
	write(w, http.StatusOK, run)
}

func (h Handler) listRuns(w http.ResponseWriter, r *http.Request) {
	owner, _ := h.Owner(r)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	runs, total, err := h.Service.List(owner, r.URL.Query().Get("douyin_uid"), limit, offset)
	if err != nil {
		write(w, http.StatusInternalServerError, map[string]string{"error": "无法读取运行记录"})
		return
	}
	write(w, http.StatusOK, map[string]any{"runs": runs, "total": total, "limit": limit, "offset": offset})
}

func (h Handler) guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := h.Owner(r); !ok {
			write(w, http.StatusUnauthorized, map[string]string{"error": "请先登录平台账号"})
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
