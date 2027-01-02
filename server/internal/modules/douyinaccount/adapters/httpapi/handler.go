package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"sparkpilot/server/internal/modules/douyinaccount/application"
	"sparkpilot/server/internal/modules/douyinaccount/domain"
	"strconv"
	"strings"
	"time"
)

type Handler struct {
	Service     *application.Service
	Accounts    *application.AccountService
	Credentials *application.CredentialService
	Owner       func(*http.Request) (string, bool)
	Admin       func(*http.Request) (string, bool)
}

func (h Handler) guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		owner, ok := h.Owner(r)
		if !ok {
			write(w, 401, map[string]string{"error": "请先登录平台账号"})
			return
		}
		if id := r.PathValue("id"); id != "" {
			snap, _, err := h.Service.Get(id)
			if err != nil || snap.OwnerID != owner {
				write(w, 404, map[string]string{"error": "登录任务不存在或不属于当前平台账号"})
				return
			}
		}
		next(w, r)
	}
}

func (h Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/douyin/login-sessions", h.guard(h.start))
	mux.HandleFunc("GET /api/v1/douyin/login-sessions/current", h.guard(h.current))
	mux.HandleFunc("GET /api/v1/douyin/login-sessions/{id}", h.guard(h.get))
	mux.HandleFunc("POST /api/v1/douyin/login-sessions/{id}/actions", h.guard(h.action))
	mux.HandleFunc("GET /api/v1/douyin/login-sessions/{id}/qr", h.guard(h.qr))
	mux.HandleFunc("GET /api/v1/douyin/login-sessions/{id}/qr-link", h.guard(h.link))
	mux.HandleFunc("GET /api/v1/douyin/accounts", h.guard(h.accounts))
	mux.HandleFunc("DELETE /api/v1/douyin/accounts/{uid}", h.guard(h.removeAccount))
	mux.HandleFunc("POST /api/v1/douyin/accounts/{uid}/credential-check", h.guard(h.startCredentialCheck))
	mux.HandleFunc("PUT /api/v1/douyin/accounts/{uid}/automatic-sending", h.guard(h.automaticSending))
	mux.HandleFunc("GET /api/v1/douyin/accounts/{uid}/automation-settings", h.guard(h.getAutomationSettings))
	mux.HandleFunc("PUT /api/v1/douyin/accounts/{uid}/automation-settings", h.guard(h.saveAutomationSettings))
	mux.HandleFunc("GET /api/v1/admin/douyin/accounts", h.adminGuard(h.adminAccounts))
	mux.HandleFunc("GET /api/v1/admin/douyin/bindings", h.adminGuard(h.adminBindings))
	mux.HandleFunc("GET /api/v1/admin/douyin/login-attempts", h.adminGuard(h.adminLoginAttempts))
	mux.HandleFunc("GET /api/v1/admin/douyin/accounts/{uid}", h.adminGuard(h.managementAccount))
	mux.HandleFunc("POST /api/v1/admin/douyin/accounts/{uid}/credential-check", h.adminGuard(h.adminCredentialCheck))
	mux.HandleFunc("GET /api/v1/admin/douyin/accounts/{uid}/automation-settings", h.adminGuard(h.managementSettings))
	mux.HandleFunc("PUT /api/v1/admin/douyin/accounts/{uid}/automation-settings", h.adminGuard(h.managementSave))
	mux.HandleFunc("PUT /api/v1/admin/douyin/accounts/{uid}/automatic-sending", h.adminGuard(h.managementAutomatic))
}

func (h Handler) adminCredentialCheck(w http.ResponseWriter, r *http.Request) {
	adminID, _ := h.Admin(r)
	ownerID, err := h.Accounts.AdminOwner(adminID, r.PathValue("uid"))
	if err != nil {
		failure(w, err)
		return
	}
	result, err := h.Credentials.Start(ownerID, r.PathValue("uid"))
	if err != nil {
		switch {
		case errors.Is(err, application.ErrAccountNotFound):
			write(w, http.StatusNotFound, map[string]string{"error": "抖音账号不存在"})
		case errors.Is(err, application.ErrCredentialCheckActive), errors.Is(err, application.ErrCredentialInvalid), errors.Is(err, application.ErrCredentialMismatch):
			write(w, http.StatusConflict, map[string]string{"error": err.Error()})
		default:
			write(w, http.StatusInternalServerError, map[string]string{"error": "无法开始检测登录凭证"})
		}
		return
	}
	if err = h.Accounts.AuditAdminAction(adminID, ownerID, r.PathValue("uid"), "admin_check_credential"); err != nil {
		write(w, http.StatusInternalServerError, map[string]string{"error": "检测已开始，但无法写入操作审计"})
		return
	}
	write(w, http.StatusAccepted, result)
}

func (h Handler) adminLoginAttempts(w http.ResponseWriter, r *http.Request) {
	limit, err := strconv.Atoi(defaultValue(r.URL.Query().Get("limit"), "20"))
	if err != nil {
		write(w, http.StatusBadRequest, map[string]string{"error": "登录记录筛选条件无效"})
		return
	}
	offset, err := strconv.Atoi(defaultValue(r.URL.Query().Get("offset"), "0"))
	if err != nil || limit < 1 || limit > 100 || offset < 0 {
		write(w, http.StatusBadRequest, map[string]string{"error": "登录记录筛选条件无效"})
		return
	}
	filter := domain.LoginAttemptFilter{
		OwnerAccount: strings.TrimSpace(r.URL.Query().Get("owner_account")),
		Status:       strings.TrimSpace(r.URL.Query().Get("status")),
		Limit:        limit,
		Offset:       offset,
	}
	validStatus := map[string]bool{"": true, "starting": true, "waiting_qr": true, "waiting_verification": true,
		"waiting_sms": true, "identifying": true, "verifying_storage": true, "logged_in": true,
		"failed": true, "cancelled": true, "expired": true}
	if !validStatus[filter.Status] {
		write(w, http.StatusBadRequest, map[string]string{"error": "登录记录状态无效"})
		return
	}
	if value := r.URL.Query().Get("created_from"); value != "" {
		parsed, parseErr := time.Parse(time.RFC3339, value)
		if parseErr != nil {
			write(w, http.StatusBadRequest, map[string]string{"error": "开始时间无效"})
			return
		}
		filter.CreatedFrom = &parsed
	}
	if value := r.URL.Query().Get("created_to"); value != "" {
		parsed, parseErr := time.Parse(time.RFC3339, value)
		if parseErr != nil {
			write(w, http.StatusBadRequest, map[string]string{"error": "结束时间无效"})
			return
		}
		filter.CreatedTo = &parsed
	}
	adminID, _ := h.Admin(r)
	page, err := h.Service.ListLoginAttempts(adminID, filter)
	if err != nil {
		write(w, http.StatusInternalServerError, map[string]string{"error": "无法读取抖音号添加记录"})
		return
	}
	write(w, http.StatusOK, page)
}

func defaultValue(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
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

func (h Handler) startCredentialCheck(w http.ResponseWriter, r *http.Request) {
	owner, _ := h.Owner(r)
	result, err := h.Credentials.Start(owner, r.PathValue("uid"))
	if err != nil {
		switch {
		case errors.Is(err, application.ErrAccountNotFound):
			write(w, http.StatusNotFound, map[string]string{"error": "抖音账号不存在或不属于当前平台账号"})
		case errors.Is(err, application.ErrCredentialCheckActive),
			errors.Is(err, application.ErrCredentialInvalid),
			errors.Is(err, application.ErrCredentialMismatch):
			write(w, http.StatusConflict, map[string]string{"error": err.Error()})
		default:
			write(w, http.StatusInternalServerError, map[string]string{"error": "无法开始登录凭证检测"})
		}
		return
	}
	write(w, http.StatusAccepted, result)
}

func write(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func failure(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	message := "request failed"
	switch {
	case errors.Is(err, application.ErrNotFound):
		status = 404
		message = err.Error()
	case errors.Is(err, application.ErrAccountNotFound):
		status = 404
		message = err.Error()
	case errors.Is(err, application.ErrBusy), errors.Is(err, application.ErrState):
		status = 409
		message = err.Error()
	case errors.Is(err, application.ErrCapacity):
		write(w, http.StatusTooManyRequests, map[string]string{"code": "login_capacity_full", "error": err.Error()})
		return
	case errors.Is(err, application.ErrSettingsIncomplete):
		status = 409
		message = err.Error()
	case errors.Is(err, application.ErrInvalidSettings), errors.Is(err, application.ErrMessageRequired), errors.Is(err, application.ErrEmojiRequired):
		status = 400
		message = err.Error()
	case errors.Is(err, application.ErrAccountLimit):
		status = 409
		message = err.Error()
	}
	write(w, status, map[string]string{"error": message})
}

func (h Handler) getAutomationSettings(w http.ResponseWriter, r *http.Request) {
	owner, _ := h.Owner(r)
	settings, err := h.Accounts.GetAutomationSettings(owner, r.PathValue("uid"))
	if err != nil {
		failure(w, err)
		return
	}
	write(w, 200, settings)
}

func (h Handler) saveAutomationSettings(w http.ResponseWriter, r *http.Request) {
	var input struct {
		MessageText        string   `json:"message_text"`
		IncludeRealTime    bool     `json:"include_real_time"`
		MessageTimeFormat  string   `json:"message_time_format"`
		DefaultContentType string   `json:"default_content_type"`
		DefaultEmojiName   string   `json:"default_emoji_name"`
		ScheduleTimes      []string `json:"schedule_times"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || decoder.Decode(&struct{}{}) != io.EOF {
		write(w, 400, map[string]string{"error": "invalid request"})
		return
	}
	owner, _ := h.Owner(r)
	settings, err := h.Accounts.SaveAutomationSettings(owner, r.PathValue("uid"), input.MessageText, input.IncludeRealTime, input.MessageTimeFormat, input.DefaultContentType, input.DefaultEmojiName, input.ScheduleTimes)
	if err != nil {
		failure(w, err)
		return
	}
	write(w, 200, settings)
}

func (h Handler) accounts(w http.ResponseWriter, r *http.Request) {
	owner, _ := h.Owner(r)
	accounts, err := h.Accounts.List(owner)
	if err != nil {
		failure(w, err)
		return
	}
	limit, err := h.Accounts.Capacity(owner)
	if err != nil {
		failure(w, err)
		return
	}
	response := map[string]any{"accounts": accounts, "account_limit": limit}
	if limit == nil {
		response["remaining_slots"] = nil
	} else {
		remaining := *limit - len(accounts)
		if remaining < 0 {
			remaining = 0
		}
		response["remaining_slots"] = remaining
	}
	write(w, 200, response)
}

func (h Handler) removeAccount(w http.ResponseWriter, r *http.Request) {
	owner, _ := h.Owner(r)
	if err := h.Accounts.Remove(owner, r.PathValue("uid")); err != nil {
		failure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h Handler) automaticSending(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Enabled *bool `json:"enabled"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || input.Enabled == nil || decoder.Decode(&struct{}{}) != io.EOF {
		write(w, 400, map[string]string{"error": "invalid request"})
		return
	}
	owner, _ := h.Owner(r)
	account, err := h.Accounts.SetAutomaticSending(owner, r.PathValue("uid"), *input.Enabled)
	if err != nil {
		failure(w, err)
		return
	}
	write(w, 200, account)
}
func (h Handler) start(w http.ResponseWriter, r *http.Request) {
	owner, _ := h.Owner(r)
	var input struct {
		ExpectedUID string `json:"expected_uid"`
	}
	if r.ContentLength != 0 {
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&input) != nil || len(input.ExpectedUID) > 128 {
			write(w, 400, map[string]string{"error": "登录参数无效"})
			return
		}
	}
	snapshot, err := h.Service.Start(owner, input.ExpectedUID)
	if err != nil {
		failure(w, err)
		return
	}
	write(w, 201, snapshot)
}
func (h Handler) current(w http.ResponseWriter, r *http.Request) {
	owner, _ := h.Owner(r)
	snapshot, ok := h.Service.Current(owner)
	if !ok {
		write(w, http.StatusOK, map[string]any{"session": nil})
		return
	}
	write(w, http.StatusOK, map[string]any{"session": snapshot})
}
func (h Handler) get(w http.ResponseWriter, r *http.Request) {
	snapshot, _, err := h.Service.Get(r.PathValue("id"))
	if err != nil {
		failure(w, err)
		return
	}
	write(w, 200, snapshot)
}

var codePattern = regexp.MustCompile(`^\d{6}$`)

func (h Handler) action(w http.ResponseWriter, r *http.Request) {
	var action domain.Action
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&action); err != nil {
		write(w, 400, map[string]string{"error": "invalid action"})
		return
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		write(w, 400, map[string]string{"error": "invalid action"})
		return
	}
	if action.Kind == "submit_sms" && !codePattern.MatchString(action.Code) {
		write(w, 400, map[string]string{"error": "短信验证码必须是6位数字"})
		return
	}
	if err := h.Service.Submit(r.PathValue("id"), action); err != nil {
		failure(w, err)
		return
	}
	write(w, 202, map[string]bool{"accepted": true})
}

func (h Handler) qr(w http.ResponseWriter, r *http.Request) {
	snapshot, qr, err := h.Service.Get(r.PathValue("id"))
	if err != nil {
		failure(w, err)
		return
	}
	if snapshot.Status != domain.WaitingQR || len(qr) == 0 {
		write(w, 409, map[string]string{"error": "qr_not_ready"})
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write(qr)
}
func (h Handler) link(w http.ResponseWriter, r *http.Request) {
	snapshot, qr, err := h.Service.Get(r.PathValue("id"))
	if err != nil {
		failure(w, err)
		return
	}
	if snapshot.Status != domain.WaitingQR || len(qr) == 0 {
		write(w, 409, map[string]string{"error": "qr_not_ready"})
		return
	}
	link, err := decodeLink(qr)
	if err != nil {
		write(w, 409, map[string]string{"error": "qr_link_unavailable", "message": "请使用扫码或远程浏览器登录"})
		return
	}
	appLink, fallbackLink, canLaunch := appLaunchLinks(link)
	write(w, 200, map[string]any{
		"qr_link":                 link,
		"qr_version":              snapshot.QRVersion,
		"can_launch_app":          canLaunch,
		"app_launch_url":          appLink,
		"app_launch_fallback_url": fallbackLink,
	})
}
