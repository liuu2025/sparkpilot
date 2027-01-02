package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"sparkpilot/server/internal/modules/sendtask/application"
	"sparkpilot/server/internal/modules/sendtask/domain"
)

type Handler struct {
	Service *application.Service
	Owner   func(*http.Request) (string, bool)
	Admin   func(*http.Request) (string, bool)
}

func (h Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/admin/automation/dry-runs", h.adminGuard(h.startAdminDryRun))
	mux.HandleFunc("GET /api/v1/automation/runs/{id}", h.guard(h.getRun))
	mux.HandleFunc("GET /api/v1/automation/runs", h.guard(h.reportList(false)))
	mux.HandleFunc("GET /api/v1/automation/runs/summary", h.guard(h.reportSummary(false)))
	mux.HandleFunc("GET /api/v1/automation/runs/{id}/targets", h.guard(h.reportTargets(false)))
	mux.HandleFunc("GET /api/v1/admin/automation/runs", h.adminGuard(h.reportList(true)))
	mux.HandleFunc("GET /api/v1/admin/automation/runs/summary", h.adminGuard(h.reportSummary(true)))
	mux.HandleFunc("GET /api/v1/admin/automation/runs/{id}/targets", h.adminGuard(h.reportTargets(true)))
	mux.HandleFunc("GET /api/v1/admin/automation/runs/{id}", h.adminGuard(h.getAll))
	mux.HandleFunc("GET /api/v1/douyin-accounts/{uid}/snapshot", h.guard(h.getSnapshot))
	mux.HandleFunc("POST /api/v1/douyin-accounts/{uid}/snapshot/sync", h.guard(h.syncSnapshot))
	mux.HandleFunc("PUT /api/v1/douyin-accounts/{uid}/snapshot/selection", h.guard(h.updateSnapshotSelection))
	mux.HandleFunc("PUT /api/v1/douyin-accounts/{uid}/snapshot/targets/content", h.guard(h.updateSnapshotTargetContents))
	mux.HandleFunc("GET /api/v1/admin/douyin-accounts/{uid}/snapshot", h.adminGuard(h.getAdminSnapshot))
	mux.HandleFunc("POST /api/v1/admin/douyin-accounts/{uid}/snapshot/sync", h.adminGuard(h.syncAdminSnapshot))
}

func (h Handler) startAdminDryRun(w http.ResponseWriter, r *http.Request) {
	var input struct {
		DouyinUID string `json:"douyin_uid"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || input.DouyinUID == "" {
		write(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	adminID, _ := h.Admin(r)
	run, err := h.Service.StartAdminDryRun(adminID, input.DouyinUID)
	if err != nil {
		switch {
		case errors.Is(err, application.ErrAccountNotFound):
			write(w, http.StatusNotFound, map[string]string{"error": "抖音账号不存在"})
		case errors.Is(err, application.ErrCredentialInvalid), errors.Is(err, application.ErrCredentialMismatch), errors.Is(err, application.ErrCredentialChecking), errors.Is(err, application.ErrNoSelectedTargets):
			write(w, http.StatusConflict, map[string]string{"error": err.Error()})
		case errors.Is(err, application.ErrRunAlreadyActive):
			write(w, http.StatusConflict, map[string]string{"error": "该抖音号已有自动化操作正在运行"})
		default:
			write(w, http.StatusInternalServerError, map[string]string{"error": "无法创建管理员只读检查"})
		}
		return
	}
	write(w, http.StatusCreated, run)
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

func (h Handler) getRun(w http.ResponseWriter, r *http.Request) {
	owner, _ := h.Owner(r)
	id := r.PathValue("id")
	var run domain.Run
	var err error
	if r.URL.Query().Get("include_targets") == "false" {
		run, err = h.Service.GetMetadata(owner, false, id)
	} else {
		run, err = h.Service.Get(owner, id)
	}
	if err != nil || run.Mode == "dry_run" {
		write(w, http.StatusNotFound, map[string]string{"error": "automation run not found"})
		return
	}
	write(w, http.StatusOK, run)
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
