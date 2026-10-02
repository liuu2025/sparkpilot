package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"sparkpilot/server/internal/modules/scheduler/application"
	"sparkpilot/server/internal/modules/scheduler/domain"
	"strconv"
	"time"
)

type Handler struct {
	Scheduler *application.Scheduler
	Owner     func(*http.Request) (string, bool)
	Admin     func(*http.Request) (string, bool)
}

func (h Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/automation/status", h.guard(h.status))
	mux.HandleFunc("GET /api/v1/automation/usage", h.guard(h.usage))
	mux.HandleFunc("PUT /api/v1/admin/automation/real-sending", h.guard(h.setSendingEnabled))
	mux.HandleFunc("POST /api/v1/automation/test-runs", h.guard(h.startTestRun))
	mux.HandleFunc("GET /api/v1/automation/jobs", h.guard(h.listJobs))
	mux.HandleFunc("GET /api/v1/automation/jobs/{id}", h.guard(h.getJob))
	mux.HandleFunc("GET /api/v1/automation/schedule-preview", h.guard(h.schedulePreview))
	mux.HandleFunc("POST /api/v1/admin/test-usage/reset", h.guard(h.resetTestUsage))
	mux.HandleFunc("GET /api/v1/admin/automation/jobs", h.adminGuard(h.listAllJobs))
	mux.HandleFunc("GET /api/v1/admin/automation/jobs/{id}", h.adminGuard(h.getAllJob))
}

func (h Handler) usage(w http.ResponseWriter, r *http.Request) {
	douyinUID := r.URL.Query().Get("douyin_uid")
	if douyinUID == "" {
		write(w, http.StatusBadRequest, map[string]string{"error": "请选择要查看的抖音号"})
		return
	}
	owner, _ := h.Owner(r)
	result, err := h.Scheduler.DailyUsage(owner, douyinUID)
	if err != nil {
		if errors.Is(err, application.ErrAccountNotFound) {
			write(w, http.StatusNotFound, map[string]string{"error": "抖音账号不存在或不属于当前平台账号"})
			return
		}
		write(w, http.StatusInternalServerError, map[string]string{"error": "无法读取今日用量，请稍后重试"})
		return
	}
	write(w, http.StatusOK, result)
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

func (h Handler) listJobs(w http.ResponseWriter, r *http.Request) {
	filter := domain.JobFilter{
		DouyinUID: r.URL.Query().Get("douyin_uid"),
		Status:    r.URL.Query().Get("status"),
		Source:    r.URL.Query().Get("source"),
		Limit:     parseInt(r.URL.Query().Get("limit"), 20),
		Offset:    parseInt(r.URL.Query().Get("offset"), 0),
	}
	if filter.Limit < 1 || filter.Limit > 100 || filter.Offset < 0 ||
		(filter.Status != "" && !oneOf(filter.Status, "queued", "running", "completed", "cancelled")) ||
		(filter.Source != "" && !oneOf(filter.Source, "scheduled", "test")) {
		write(w, http.StatusBadRequest, map[string]string{"error": "invalid job filter"})
		return
	}
	owner, _ := h.Owner(r)
	page, err := h.Scheduler.ListJobs(owner, filter)
	if err != nil {
		write(w, http.StatusInternalServerError, map[string]string{"error": "无法读取任务列表"})
		return
	}
	write(w, http.StatusOK, page)
}

func (h Handler) schedulePreview(w http.ResponseWriter, r *http.Request) {
	owner, _ := h.Owner(r)
	previews, err := h.Scheduler.PreviewSchedules(owner, time.Now())
	if err != nil {
		write(w, http.StatusInternalServerError, map[string]string{"error": "无法计算发送计划"})
		return
	}
	write(w, http.StatusOK, map[string]any{"schedules": previews})
}

func (h Handler) status(w http.ResponseWriter, _ *http.Request) {
	write(w, http.StatusOK, map[string]bool{"real_sending_enabled": h.Scheduler != nil && h.Scheduler.Enabled()})
}

func (h Handler) setSendingEnabled(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Enabled *bool `json:"enabled"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || input.Enabled == nil {
		write(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	owner, _ := h.Owner(r)
	if err := h.Scheduler.SetEnabled(owner, *input.Enabled); err != nil {
		write(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}
	write(w, http.StatusOK, map[string]bool{"real_sending_enabled": h.Scheduler.Enabled()})
}

func (h Handler) startTestRun(w http.ResponseWriter, r *http.Request) {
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
	job, err := h.Scheduler.EnqueueTest(owner, input.DouyinUID)
	if err != nil {
		switch {
		case errors.Is(err, application.ErrSendingDisabled), errors.Is(err, application.ErrDailyTestLimit), errors.Is(err, application.ErrMessageEmpty), errors.Is(err, application.ErrSubscriptionEnded),
			errors.Is(err, application.ErrCredentialInvalid), errors.Is(err, application.ErrCredentialMismatch), errors.Is(err, application.ErrCredentialChecking):
			write(w, http.StatusConflict, map[string]string{"error": err.Error()})
		case errors.Is(err, application.ErrAccountNotFound):
			write(w, http.StatusNotFound, map[string]string{"error": "抖音账号不存在或不属于当前平台账号"})
		default:
			write(w, http.StatusInternalServerError, map[string]string{"error": "无法创建测试发送任务"})
		}
		return
	}
	write(w, http.StatusCreated, job)
}

func (h Handler) getJob(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		write(w, http.StatusBadRequest, map[string]string{"error": "invalid job id"})
		return
	}
	owner, _ := h.Owner(r)
	job, err := h.Scheduler.GetJob(owner, id)
	if err != nil {
		write(w, http.StatusNotFound, map[string]string{"error": "execution job not found"})
		return
	}
	write(w, http.StatusOK, job)
}

func (h Handler) resetTestUsage(w http.ResponseWriter, r *http.Request) {
	var input struct {
		PlatformAccount string `json:"platform_account"`
		DouyinUID       string `json:"douyin_uid"`
		LocalDate       string `json:"local_date"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || input.PlatformAccount == "" || input.DouyinUID == "" {
		write(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	owner, _ := h.Owner(r)
	if err := h.Scheduler.ResetDailyTestUsage(owner, input.PlatformAccount, input.DouyinUID, input.LocalDate); err != nil {
		switch {
		case errors.Is(err, application.ErrInvalidDate):
			write(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		case errors.Is(err, application.ErrAccountNotFound):
			write(w, http.StatusNotFound, map[string]string{"error": "目标平台账号或抖音号不存在"})
		default:
			write(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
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

func oneOf(value string, allowed ...string) bool {
	for _, item := range allowed {
		if value == item {
			return true
		}
	}
	return false
}
