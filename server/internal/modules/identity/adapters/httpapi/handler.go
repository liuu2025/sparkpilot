package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"sparkpilot/server/internal/modules/identity/application"
	"strings"
	"time"
)

type Handler struct {
	Service           *application.Service
	Wechat            WechatVerification
	RecoveryRedirect  string
	LocalTestAccounts map[string]bool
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
		sessionToken := token(r)
		user, expires, ok := h.Service.RefreshSession(sessionToken)
		if !ok {
			reply(w, 401, map[string]string{"error": "请先登录平台账号"})
			return
		}
		setSessionCookieUntil(w, r, sessionToken, expires)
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
	mux.HandleFunc("GET /api/v1/auth/wechat/code-login", h.currentWechatCodeLogin)
	mux.HandleFunc("GET /api/v1/auth/wechat/context", h.wechatContext)
	mux.HandleFunc("POST /api/v1/auth/recovery-sessions", h.recoverySession)
	mux.HandleFunc("GET /api/v1/auth/recovery", h.recoveryLink)
	if len(h.LocalTestAccounts) > 0 {
		mux.HandleFunc("GET /api/v1/auth/local-test-accounts", h.localTestAccounts)
		mux.HandleFunc("POST /api/v1/auth/local-test-login", h.localTestLogin)
	}
	mux.HandleFunc("GET /api/v1/admin/platform-users", h.adminGuard(h.listUsers))
	mux.HandleFunc("PUT /api/v1/admin/platform-users/{account}/status", h.adminGuard(h.setUserStatus))
}

func (h Handler) localTestAccounts(w http.ResponseWriter, _ *http.Request) {
	reply(w, http.StatusOK, map[string]any{"accounts": h.Service.LocalTestAccounts(h.LocalTestAccounts)})
}

func (h Handler) localTestLogin(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Account string `json:"account"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || decoder.Decode(&struct{}{}) != io.EOF {
		reply(w, http.StatusBadRequest, map[string]string{"error": "请选择本地测试账号"})
		return
	}
	token, user, err := h.Service.LoginLocalTest(strings.TrimSpace(input.Account), h.LocalTestAccounts)
	if err != nil {
		reply(w, http.StatusForbidden, map[string]string{"error": "该本地测试账号不可用"})
		return
	}
	setSessionCookie(w, r, token)
	reply(w, http.StatusOK, map[string]any{"user": user})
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
	setSessionCookieUntil(w, r, sessionToken, time.Now().Add(application.SessionIdleTimeout))
}

func setSessionCookieUntil(w http.ResponseWriter, r *http.Request, sessionToken string, expires time.Time) {
	remaining := time.Until(expires)
	maxAge := int((remaining + time.Second - 1) / time.Second)
	if maxAge < 1 {
		maxAge = 1
	}
	http.SetCookie(w, &http.Cookie{Name: "sparkpilot_session", Value: sessionToken, Path: "/", HttpOnly: true,
		Secure: requestIsSecure(r), SameSite: http.SameSiteStrictMode, MaxAge: maxAge, Expires: expires.UTC()})
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: "sparkpilot_session", Path: "/", MaxAge: -1, HttpOnly: true,
		Secure: requestIsSecure(r), SameSite: http.SameSiteStrictMode})
}

func requestIsSecure(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]), "https")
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
