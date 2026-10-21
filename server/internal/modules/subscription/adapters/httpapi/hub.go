package httpapi

import (
	"errors"
	"net/http"
	"sparkpilot/server/internal/modules/subscription/application"
	"sparkpilot/server/internal/modules/subscription/domain"
	"time"
)

func (h Handler) hubRedemptions(w http.ResponseWriter, r *http.Request) {
	if h.Service.Center == nil {
		write(w, 200, map[string]any{"enabled": false, "records": []any{}})
		return
	}
	owner, _ := h.Owner(r)
	rows, err := h.Service.Center.List(owner)
	if err != nil {
		write(w, 500, map[string]string{"error": "暂时无法读取兑换记录"})
		return
	}
	write(w, 200, map[string]any{"enabled": true, "records": rows})
}
func (h Handler) adminHubRedemptions(w http.ResponseWriter, r *http.Request) {
	owner, _ := h.Owner(r)
	if h.Service.Center == nil {
		if _, err := h.Service.ListAdminEntitlements(owner, domain.AdminEntitlementFilter{Limit: 1}); err != nil {
			writeServiceError(w, err)
			return
		}
		write(w, 200, map[string]any{"enabled": false, "records": []any{}})
		return
	}
	rows, err := h.Service.Center.Store.AdminHub(owner, h.Service.Center.AppID)
	if err != nil {
		if errors.Is(err, application.ErrAdminRequired) {
			writeServiceError(w, err)
		} else {
			write(w, 500, map[string]string{"error": "暂时无法读取中枢兑换记录"})
		}
		return
	}
	write(w, 200, map[string]any{"enabled": true, "records": rows})
}
func (h Handler) redeemHub(w http.ResponseWriter, r *http.Request) {
	if h.Service.Center == nil {
		write(w, 503, map[string]string{"error": application.ErrHubUnavailable.Error()})
		return
	}
	owner, _ := h.Owner(r)
	keys := []string{"owner:" + owner, "ip:" + clientIP(r)}
	if !h.Limiter.allow(keys, time.Now()) {
		write(w, 429, map[string]string{"error": "兑换请求过多，请稍后再试"})
		return
	}
	var in struct {
		Code string `json:"code"`
	}
	if !decode(w, r, &in) {
		return
	}
	v, err := h.Service.Center.Start(owner, in.Code)
	if err != nil {
		h.Limiter.fail(keys, time.Now())
		if errors.Is(err, application.ErrHubPending) || errors.Is(err, application.ErrCodeRequired) || errors.Is(err, application.ErrCodeUsed) {
			writeServiceError(w, err)
		} else {
			write(w, 503, map[string]string{"error": "兑换记录暂时无法保存，请稍后重试"})
		}
		return
	}
	if v.State == "rejected" {
		h.Limiter.fail(keys, time.Now())
	} else {
		h.Limiter.reset(keys)
	}
	write(w, 200, v)
}
