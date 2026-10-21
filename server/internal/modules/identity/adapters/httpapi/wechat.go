package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"sparkpilot/server/internal/modules/identity/application"
	"sparkpilot/server/internal/modules/identity/domain"
)

const verificationFlowCookie = "sparkpilot_verification_flow"

type WechatVerification interface {
	Start(domain.VerificationPurpose, string, string) (domain.VerificationAttempt, error)
	Check(string, string, string) (domain.VerificationAttempt, string, error)
	LoginWithUniversalCode(string, ...string) (string, domain.User, bool, error)
}

// Establish the browser binding in a separate round trip before a remote
// mutation. Losing that first mutation's entire response must not lose the
// only copy of the browser's recovery credential.
func (h Handler) wechatContext(w http.ResponseWriter, r *http.Request) {
	flow := verificationFlowToken(r)
	if flow == "" {
		var err error
		flow, err = newVerificationFlowToken()
		if err != nil {
			reply(w, 500, map[string]string{"error": "暂时无法创建浏览器验证会话"})
			return
		}
	}
	setVerificationFlowCookie(w, r, flow)
	w.WriteHeader(http.StatusNoContent)
}

func (h Handler) currentWechatCodeLogin(w http.ResponseWriter, r *http.Request) {
	service, ok := h.Wechat.(interface {
		CurrentUniversal(string) (domain.VerificationAttempt, string, error)
	})
	if !ok {
		reply(w, 200, map[string]any{"attempt": nil})
		return
	}
	attempt, session, err := service.CurrentUniversal(verificationFlowToken(r))
	if errors.Is(err, application.ErrAttemptNotFound) {
		reply(w, 200, map[string]any{"attempt": nil})
		return
	}
	// A known attempt is returned even on a transient hub error, so the browser
	// can retain its opaque ID and continue through the normal local poll route.
	if attempt.ID == "" {
		reply(w, 502, map[string]string{"error": "暂时无法恢复登录验证"})
		return
	}
	if err == nil && attempt.Status == "verified" && session != "" {
		setSessionCookie(w, r, session)
	}
	reply(w, 200, map[string]any{"attempt": attempt})
}

func verificationFlowToken(r *http.Request) string {
	if cookie, err := r.Cookie(verificationFlowCookie); err == nil {
		return cookie.Value
	}
	return ""
}

func newVerificationFlowToken() (string, error) {
	value := make([]byte, 32)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return hex.EncodeToString(value), nil
}

func setVerificationFlowCookie(w http.ResponseWriter, r *http.Request, value string) {
	http.SetCookie(w, &http.Cookie{Name: verificationFlowCookie, Value: value, Path: "/api/v1/auth/wechat",
		HttpOnly: true, Secure: requestIsSecure(r), SameSite: http.SameSiteStrictMode, MaxAge: 1200})
}

func (h Handler) startWechatAttempt(w http.ResponseWriter, r *http.Request) {
	if h.Wechat == nil {
		reply(w, http.StatusServiceUnavailable, map[string]string{"error": "微信公众号验证暂不可用"})
		return
	}
	var input struct {
		Purpose domain.VerificationPurpose `json:"purpose"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil {
		reply(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	if input.Purpose == "" {
		input.Purpose = domain.PurposeLogin
	}
	ownerID := ""
	if input.Purpose == domain.PurposeCancelAccount {
		var ok bool
		ownerID, ok = h.Owner(r)
		if !ok {
			reply(w, http.StatusUnauthorized, map[string]string{"error": "请先登录平台账号"})
			return
		}
	}
	flowToken := verificationFlowToken(r)
	if flowToken == "" {
		var err error
		flowToken, err = newVerificationFlowToken()
		if err != nil {
			reply(w, http.StatusInternalServerError, map[string]string{"error": "暂时无法创建浏览器验证会话"})
			return
		}
	}
	setVerificationFlowCookie(w, r, flowToken)
	attempt, err := h.Wechat.Start(input.Purpose, ownerID, flowToken)
	if err != nil {
		if errors.Is(err, application.ErrRegistrationInvalid) {
			reply(w, http.StatusBadRequest, map[string]string{"error": "不支持的验证用途"})
			return
		}
		reply(w, http.StatusBadGateway, map[string]string{"error": "暂时无法申请微信公众号验证码"})
		return
	}
	reply(w, http.StatusCreated, attempt)
}

func (h Handler) checkWechatAttempt(w http.ResponseWriter, r *http.Request) {
	if h.Wechat == nil {
		reply(w, http.StatusServiceUnavailable, map[string]string{"error": "微信公众号验证暂不可用"})
		return
	}
	requester, _ := h.Owner(r)
	attempt, sessionToken, err := h.Wechat.Check(r.PathValue("id"), requester, verificationFlowToken(r))
	if err != nil {
		switch {
		case errors.Is(err, application.ErrAttemptNotFound):
			reply(w, http.StatusNotFound, map[string]string{"error": "验证请求不存在或已过期"})
		case errors.Is(err, application.ErrAttemptOwnerMismatch), errors.Is(err, application.ErrIdentityMismatch):
			reply(w, http.StatusForbidden, map[string]string{"error": "本次微信验证与当前平台账号不匹配"})
		case errors.Is(err, application.ErrAttemptBrowserMismatch):
			reply(w, http.StatusForbidden, map[string]string{"error": "本次验证不属于当前浏览器，请重新申请验证码"})
		case errors.Is(err, application.ErrAdminCancellation):
			reply(w, http.StatusConflict, map[string]string{"error": "唯一管理员必须先在服务器转移管理员身份，才能注销账号"})
		case errors.Is(err, application.ErrAccountDisabled):
			reply(w, http.StatusForbidden, map[string]string{"error": "平台账号已被管理员禁用"})
		case errors.Is(err, application.ErrAttemptIntegrity):
			reply(w, http.StatusConflict, map[string]string{"error": "验证码校验上下文不一致，请重新申请"})
		default:
			reply(w, http.StatusBadGateway, map[string]string{"error": "微信公众号验证状态暂时无法确认，请稍后重试"})
		}
		return
	}
	if attempt.Status == "verified" && sessionToken != "" {
		setSessionCookie(w, r, sessionToken)
	}
	if attempt.Status == "cancelled" {
		clearSessionCookie(w, r)
	}
	reply(w, http.StatusOK, attempt)
}

func (h Handler) loginWithWechatCode(w http.ResponseWriter, r *http.Request) {
	if h.Wechat == nil {
		reply(w, http.StatusServiceUnavailable, map[string]string{"error": "微信公众号验证暂不可用"})
		return
	}
	var input struct {
		Code string `json:"code"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil {
		reply(w, http.StatusBadRequest, map[string]string{"error": "请求内容不正确"})
		return
	}
	flowToken := verificationFlowToken(r)
	if flowToken == "" {
		var err error
		flowToken, err = newVerificationFlowToken()
		if err != nil {
			reply(w, 500, map[string]string{"error": "暂时无法创建验证会话"})
			return
		}
	}
	setVerificationFlowCookie(w, r, flowToken)
	sessionToken, user, registered, err := h.Wechat.LoginWithUniversalCode(input.Code, flowToken)
	if err != nil {
		switch {
		case errors.Is(err, application.ErrUniversalCodeFormat):
			reply(w, http.StatusBadRequest, map[string]string{"error": "请输入公众号提供的6位数字验证码"})
		case errors.Is(err, application.ErrUniversalCodeInvalid):
			reply(w, http.StatusUnauthorized, map[string]string{"error": "验证码无效、已过期或已经使用"})
		case errors.Is(err, application.ErrAccountDisabled):
			reply(w, http.StatusForbidden, map[string]string{"error": "平台账号已被管理员禁用"})
		default:
			log.Printf("wechat universal code verification failed")
			reply(w, http.StatusBadGateway, map[string]string{"error": "微信公众号验证码暂时无法核销，请稍后重试"})
		}
		return
	}
	setSessionCookie(w, r, sessionToken)
	reply(w, http.StatusOK, map[string]any{"user": user, "registered": registered})
}
