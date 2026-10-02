package httpapi

import (
	"encoding/json"
	"net/http"
	"sparkpilot/server/internal/modules/identity/application"
	"strings"
)

type Handler struct {
	Service          *application.Service
	Wechat           *application.WechatService
	RecoveryRedirect string
}

func token(r *http.Request) string {
	if value := r.Header.Get("Authorization"); strings.HasPrefix(value, "Bearer ") {
		return strings.TrimPrefix(value, "Bearer ")
	}
	if c, err := r.Cookie("sparkpilot_session"); err == nil {
		return c.Value
	}
	return ""
}
func reply(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
func (h Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/auth/me", func(w http.ResponseWriter, r *http.Request) {
		user, ok := h.Service.Authenticate(token(r))
		if !ok {
			reply(w, 401, map[string]string{"error": "请先登录平台账号"})
			return
		}
		reply(w, 200, user)
	})
	mux.HandleFunc("POST /api/v1/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		h.Service.Logout(token(r))
		clearSessionCookie(w, r)
		w.WriteHeader(204)
	})
	mux.HandleFunc("POST /api/v1/auth/wechat/attempts", h.startWechatAttempt)
	mux.HandleFunc("GET /api/v1/auth/wechat/attempts/{id}", h.checkWechatAttempt)
	mux.HandleFunc("POST /api/v1/auth/wechat/code-login", h.loginWithWechatCode)
	mux.HandleFunc("POST /api/v1/auth/recovery-sessions", h.recoverySession)
	mux.HandleFunc("GET /api/v1/auth/recovery", h.recoveryLink)
	mux.HandleFunc("GET /api/v1/admin/platform-users", h.adminGuard(h.listUsers))
	mux.HandleFunc("PUT /api/v1/admin/platform-users/{account}/status", h.adminGuard(h.setUserStatus))
}

func (h Handler) recoverySession(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Token string `json:"token"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil {
		reply(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	sessionToken, user, err := h.Service.ConsumeAdminRecoveryToken(input.Token)
	if err != nil {
		reply(w, http.StatusUnauthorized, map[string]string{"error": "恢复链接无效或已过期"})
		return
	}
	setSessionCookie(w, r, sessionToken)
	reply(w, http.StatusOK, map[string]any{"user": user, "access_token": sessionToken})
}

func (h Handler) recoveryLink(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Referrer-Policy", "no-referrer")
	sessionToken, _, err := h.Service.ConsumeAdminRecoveryToken(r.URL.Query().Get("token"))
	if err != nil {
		reply(w, http.StatusUnauthorized, map[string]string{"error": "恢复链接无效或已过期"})
		return
	}
	setSessionCookie(w, r, sessionToken)
	destination := h.RecoveryRedirect
	if destination == "" {
		destination = "/"
	}
	http.Redirect(w, r, destination, http.StatusSeeOther)
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, sessionToken string) {
	http.SetCookie(w, &http.Cookie{Name: "sparkpilot_session", Value: sessionToken, Path: "/", HttpOnly: true,
		Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode, MaxAge: 86400})
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: "sparkpilot_session", Path: "/", MaxAge: -1, HttpOnly: true,
		Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode})
}

// Owner is derived from an authenticated session, never from request JSON.
func (h Handler) Owner(r *http.Request) (string, bool) {
	user, ok := h.Service.Authenticate(token(r))
	return user.ID, ok
}

func (h Handler) Admin(r *http.Request) (string, bool) {
	user, ok := h.Service.Authenticate(token(r))
	return user.ID, ok && user.Role == "admin" && user.Status == "active"
}

func (h Handler) adminGuard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := h.Admin(r); !ok {
			reply(w, http.StatusForbidden, map[string]string{"error": "需要管理员权限"})
			return
		}
		next(w, r)
	}
}
