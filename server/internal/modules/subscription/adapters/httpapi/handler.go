package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"sparkpilot/server/internal/modules/subscription/application"
	"sparkpilot/server/internal/modules/subscription/domain"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Handler struct {
	Service *application.Service
	Owner   func(*http.Request) (string, bool)
	Limiter *redeemLimiter
}

func NewHandler(service *application.Service, owner func(*http.Request) (string, bool)) Handler {
	return Handler{Service: service, Owner: owner, Limiter: &redeemLimiter{failures: map[string][]time.Time{}}}
}

func (h Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/subscription/hub-redemptions", h.guard(h.hubRedemptions))
	mux.HandleFunc("GET /api/v1/admin/subscription/hub-redemptions", h.guard(h.adminHubRedemptions))
	mux.HandleFunc("POST /api/v1/subscription/hub-redemptions", h.guard(h.redeemHub))
	mux.HandleFunc("GET /api/v1/subscription", h.guard(h.status))
	mux.HandleFunc("GET /api/v1/subscription/entitlements", h.guard(h.entitlements))
	mux.HandleFunc("GET /api/v1/subscription/offers", h.guard(h.offers))
	mux.HandleFunc("POST /api/v1/subscription/offers/{id}/claim", h.guard(h.claim))
	mux.HandleFunc("POST /api/v1/admin/subscription/offers", h.guard(h.createOffer))
	mux.HandleFunc("GET /api/v1/admin/subscription/offers", h.guard(h.adminOffers))
	mux.HandleFunc("GET /api/v1/admin/subscription/offers/{id}", h.guard(h.adminOffer))
	mux.HandleFunc("PUT /api/v1/admin/subscription/offers/{id}", h.guard(h.renameOffer))
	mux.HandleFunc("GET /api/v1/admin/subscription/offers/{id}/claims", h.guard(h.offerClaims))
	mux.HandleFunc("POST /api/v1/admin/subscription/offers/{id}/withdraw", h.guard(h.withdrawOffer))
	mux.HandleFunc("POST /api/v1/admin/subscription/grants", h.guard(h.grant))
	mux.HandleFunc("GET /api/v1/admin/subscription/grants/bulk-estimate", h.guard(h.bulkGrantEstimate))
	mux.HandleFunc("POST /api/v1/admin/subscription/grants/bulk", h.guard(h.bulkGrant))
	mux.HandleFunc("GET /api/v1/admin/subscription/entitlements", h.guard(h.adminEntitlements))
	mux.HandleFunc("GET /api/v1/subscription/plan-tiers", h.guard(h.planTiers))
	mux.HandleFunc("GET /api/v1/admin/subscription/plan-tiers", h.guard(h.adminPlanTiers))
	mux.HandleFunc("POST /api/v1/admin/subscription/plan-tiers", h.guard(h.createPlanTier))
	mux.HandleFunc("PUT /api/v1/admin/subscription/plan-tiers/{tier}", h.guard(h.updatePlanTier))
	mux.HandleFunc("DELETE /api/v1/admin/subscription/plan-tiers/{tier}", h.guard(h.deletePlanTier))
	mux.HandleFunc("GET /api/v1/subscription/quota-ledger", h.guard(h.quotaLedger))
	mux.HandleFunc("GET /api/v1/admin/subscription/quota-settings", h.guard(h.quotaSettings))
	mux.HandleFunc("PUT /api/v1/admin/subscription/quota-settings", h.guard(h.scheduleQuota))
	mux.HandleFunc("POST /api/v1/admin/subscription/quota-grants", h.guard(h.grantQuota))
	mux.HandleFunc("GET /api/v1/admin/subscription/quota-grants/bulk-estimate", h.guard(h.bulkQuotaGrantEstimate))
	mux.HandleFunc("POST /api/v1/admin/subscription/quota-grants/bulk", h.guard(h.bulkGrantQuota))
	mux.HandleFunc("GET /api/v1/admin/subscription/quota-ledger", h.guard(h.adminQuotaLedger))
	mux.HandleFunc("POST /api/v1/admin/subscription/long-term", h.guard(h.grantLongTerm))
	mux.HandleFunc("GET /api/v1/admin/subscription/long-term", h.guard(h.listLongTerm))
	mux.HandleFunc("DELETE /api/v1/admin/subscription/long-term/{account}", h.guard(h.revokeLongTerm))
	mux.HandleFunc("POST /api/v1/subscription/redemptions", h.guard(h.redeem))
	mux.HandleFunc("POST /api/v1/subscription/quota-redemptions", h.guard(h.redeemQuotaCode))
	mux.HandleFunc("GET /api/v1/admin/subscription/codes", h.guard(h.listCodes))
	mux.HandleFunc("POST /api/v1/admin/subscription/codes", h.guard(h.generateCodes))
	mux.HandleFunc("POST /api/v1/admin/subscription/codes/reveal", h.guard(h.revealCodes))
	mux.HandleFunc("POST /api/v1/admin/subscription/codes/{id}/copy", h.guard(h.copyCode))
	mux.HandleFunc("POST /api/v1/admin/subscription/codes/{id}/revoke", h.guard(h.revokeCode))
	mux.HandleFunc("GET /api/v1/admin/subscription/quota-codes", h.guard(h.listQuotaCodes))
	mux.HandleFunc("POST /api/v1/admin/subscription/quota-codes", h.guard(h.generateQuotaCodes))
	mux.HandleFunc("POST /api/v1/admin/subscription/quota-codes/reveal", h.guard(h.revealQuotaCodes))
	mux.HandleFunc("POST /api/v1/admin/subscription/quota-codes/{id}/copy", h.guard(h.copyQuotaCode))
	mux.HandleFunc("POST /api/v1/admin/subscription/quota-codes/{id}/revoke", h.guard(h.revokeQuotaCode))
}

func (h Handler) redeemQuotaCode(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Text string `json:"text"`
	}
	if !decode(w, r, &in) {
		return
	}
	owner, _ := h.Owner(r)
	result, err := h.Service.RedeemQuotaCode(owner, in.Text)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	status := http.StatusCreated
	if result.AlreadyRedeemed {
		status = http.StatusOK
	}
	write(w, status, result)
}
func (h Handler) generateQuotaCodes(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Amount int `json:"amount"`
		Count  int `json:"count"`
	}
	if !decode(w, r, &in) {
		return
	}
	admin, _ := h.Owner(r)
	v, err := h.Service.GenerateQuotaCodes(admin, in.Amount, in.Count)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	write(w, 201, map[string]any{"codes": v})
}
func (h Handler) listQuotaCodes(w http.ResponseWriter, r *http.Request) {
	f := domain.QuotaCodeFilter{Status: strings.TrimSpace(r.URL.Query().Get("status")), TargetAccount: strings.TrimSpace(r.URL.Query().Get("target_account")), Limit: parseInt(r.URL.Query().Get("limit"), 50), Offset: parseInt(r.URL.Query().Get("offset"), 0)}
	if c := strings.TrimSpace(r.URL.Query().Get("code")); c != "" {
		f.CodeHash = application.RedemptionCodeHash(strings.ToUpper(c))
	}
	admin, _ := h.Owner(r)
	v, err := h.Service.ListQuotaCodes(admin, f)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	write(w, 200, v)
}
func (h Handler) revealQuotaCodes(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDs []string `json:"ids"`
	}
	if !decode(w, r, &in) {
		return
	}
	admin, _ := h.Owner(r)
	v, err := h.Service.RevealQuotaCodes(admin, in.IDs)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	write(w, 200, map[string]any{"codes": v})
}
func (h Handler) copyQuotaCode(w http.ResponseWriter, r *http.Request) {
	admin, _ := h.Owner(r)
	v, err := h.Service.QuotaCodeMessage(admin, r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	write(w, 200, map[string]string{"message": v})
}
func (h Handler) revokeQuotaCode(w http.ResponseWriter, r *http.Request) {
	admin, _ := h.Owner(r)
	if err := h.Service.RevokeQuotaCode(admin, r.PathValue("id")); err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(204)
}

func (h Handler) redeem(w http.ResponseWriter, r *http.Request) {
	owner, _ := h.Owner(r)
	keys := []string{"owner:" + owner, "ip:" + clientIP(r)}
	if !h.Limiter.allow(keys, time.Now()) {
		write(w, http.StatusTooManyRequests, map[string]string{"error": "兑换失败次数过多，请稍后再试"})
		return
	}
	var input struct {
		Text string `json:"text"`
	}
	if !decode(w, r, &input) {
		h.Limiter.fail(keys, time.Now())
		return
	}
	result, err := h.Service.RedeemCode(owner, input.Text)
	if err != nil {
		h.Limiter.fail(keys, time.Now())
		writeServiceError(w, err)
		return
	}
	h.Limiter.reset(keys)
	status := http.StatusCreated
	if result.AlreadyRedeemed {
		status = http.StatusOK
	}
	write(w, status, result)
}

func (h Handler) generateCodes(w http.ResponseWriter, r *http.Request) {
	var input struct {
		DurationDays int `json:"duration_days"`
		Count        int `json:"count"`
	}
	if !decode(w, r, &input) {
		return
	}
	admin, _ := h.Owner(r)
	result, err := h.Service.GenerateRedemptionCodes(admin, domain.GenerateRedemptionCodes{DurationDays: input.DurationDays, Count: input.Count})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	write(w, http.StatusCreated, map[string]any{"codes": result})
}

func (h Handler) listCodes(w http.ResponseWriter, r *http.Request) {
	filter := domain.RedemptionCodeFilter{
		Status: strings.TrimSpace(r.URL.Query().Get("status")), TargetAccount: strings.TrimSpace(r.URL.Query().Get("target_account")),
		Limit: parseInt(r.URL.Query().Get("limit"), 50), Offset: parseInt(r.URL.Query().Get("offset"), 0),
	}
	if filter.Limit < 1 || filter.Limit > 100 || filter.Offset < 0 || (filter.Status != "" && filter.Status != "unused" && filter.Status != "redeemed" && filter.Status != "revoked") {
		write(w, http.StatusBadRequest, map[string]string{"error": "卡密筛选条件无效"})
		return
	}
	if value := r.URL.Query().Get("duration_days"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 || parsed > 365 {
			write(w, http.StatusBadRequest, map[string]string{"error": "套餐天数无效"})
			return
		}
		filter.DurationDays = &parsed
	}
	if value := strings.TrimSpace(r.URL.Query().Get("code")); value != "" {
		codes := application.ExtractRedemptionCodes(value)
		if len(codes) != 1 {
			write(w, http.StatusBadRequest, map[string]string{"error": "完整卡密格式无效"})
			return
		}
		filter.CodeHash = application.RedemptionCodeHash(codes[0])
	}
	var ok bool
	if filter.CreatedFrom, ok = queryTime(r.URL.Query().Get("created_from")); !ok {
		write(w, http.StatusBadRequest, map[string]string{"error": "创建开始时间无效"})
		return
	}
	if filter.CreatedTo, ok = queryTime(r.URL.Query().Get("created_to")); !ok {
		write(w, http.StatusBadRequest, map[string]string{"error": "创建结束时间无效"})
		return
	}
	admin, _ := h.Owner(r)
	result, err := h.Service.ListRedemptionCodes(admin, filter)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	write(w, http.StatusOK, result)
}

func (h Handler) revealCodes(w http.ResponseWriter, r *http.Request) {
	var input struct {
		IDs []string `json:"ids"`
	}
	if !decode(w, r, &input) {
		return
	}
	admin, _ := h.Owner(r)
	result, err := h.Service.RevealRedemptionCodes(admin, input.IDs)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	write(w, http.StatusOK, map[string]any{"codes": result})
}

func (h Handler) copyCode(w http.ResponseWriter, r *http.Request) {
	admin, _ := h.Owner(r)
	message, err := h.Service.RedemptionCodeMessage(admin, r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	write(w, http.StatusOK, map[string]string{"message": message})
}

func (h Handler) revokeCode(w http.ResponseWriter, r *http.Request) {
	admin, _ := h.Owner(r)
	if err := h.Service.RevokeRedemptionCode(admin, r.PathValue("id")); err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeServiceError(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	switch {
	case errors.Is(err, application.ErrAdminRequired):
		status = http.StatusForbidden
	case errors.Is(err, application.ErrHubPending):
		status = http.StatusConflict
	case errors.Is(err, application.ErrCodeNotFound):
		status = http.StatusNotFound
	case errors.Is(err, application.ErrOfferNotFound):
		status = http.StatusNotFound
	case errors.Is(err, application.ErrCodeUsed), errors.Is(err, application.ErrCodeRevoked), errors.Is(err, application.ErrCodeAlreadyOwned), errors.Is(err, application.ErrOfferWithdrawn), errors.Is(err, application.ErrOfferEnded), errors.Is(err, application.ErrTierInUse):
		status = http.StatusConflict
	}
	write(w, status, map[string]string{"error": err.Error()})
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

func queryTime(value string) (*time.Time, bool) {
	if value == "" {
		return nil, true
	}
	parsed, err := time.Parse(time.RFC3339, value)
	return &parsed, err == nil
}

func clientIP(r *http.Request) string {
	if forwarded := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-For"), ",")[0]); net.ParseIP(forwarded) != nil {
		return forwarded
	}
	if real := strings.TrimSpace(r.Header.Get("X-Real-IP")); net.ParseIP(real) != nil {
		return real
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

type redeemLimiter struct {
	mu       sync.Mutex
	failures map[string][]time.Time
}

func (l *redeemLimiter) allow(keys []string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, key := range keys {
		l.failures[key] = recentFailures(l.failures[key], now)
		if len(l.failures[key]) >= 10 {
			return false
		}
	}
	return true
}

func (l *redeemLimiter) fail(keys []string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, key := range keys {
		l.failures[key] = append(recentFailures(l.failures[key], now), now)
	}
}

func (l *redeemLimiter) reset(keys []string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, key := range keys {
		delete(l.failures, key)
	}
}

func recentFailures(values []time.Time, now time.Time) []time.Time {
	cutoff := now.Add(-5 * time.Minute)
	index := 0
	for index < len(values) && values[index].Before(cutoff) {
		index++
	}
	return values[index:]
}

func (h Handler) status(w http.ResponseWriter, r *http.Request) {
	owner, _ := h.Owner(r)
	result, err := h.Service.Status(owner)
	if err != nil {
		write(w, 500, map[string]string{"error": "无法读取套餐状态"})
		return
	}
	write(w, 200, result)
}

func (h Handler) entitlements(w http.ResponseWriter, r *http.Request) {
	filter := domain.EntitlementFilter{
		State:  strings.TrimSpace(r.URL.Query().Get("state")),
		Limit:  parseInt(r.URL.Query().Get("limit"), 20),
		Offset: parseInt(r.URL.Query().Get("offset"), 0),
	}
	owner, _ := h.Owner(r)
	result, err := h.Service.ListEntitlements(owner, filter)
	if err != nil {
		if errors.Is(err, application.ErrInvalidPackage) {
			write(w, http.StatusBadRequest, map[string]string{"error": "套餐记录筛选条件无效"})
		} else {
			write(w, http.StatusInternalServerError, map[string]string{"error": "无法读取套餐记录"})
		}
		return
	}
	write(w, http.StatusOK, result)
}

func (h Handler) offers(w http.ResponseWriter, r *http.Request) {
	owner, _ := h.Owner(r)
	result, err := h.Service.ListOffers(owner)
	if err != nil {
		write(w, 500, map[string]string{"error": "无法读取可领取套餐"})
		return
	}
	write(w, 200, map[string]any{"offers": result})
}

func (h Handler) claim(w http.ResponseWriter, r *http.Request) {
	owner, _ := h.Owner(r)
	result, err := h.Service.Claim(owner, r.PathValue("id"))
	if err != nil {
		status := http.StatusConflict
		if errors.Is(err, application.ErrOfferNotFound) {
			status = http.StatusNotFound
		}
		write(w, status, map[string]string{"error": err.Error()})
		return
	}
	write(w, http.StatusCreated, result)
}

type packageInput struct {
	RequestID      string `json:"request_id"`
	Name           string `json:"name"`
	TierCode       string `json:"tier_code"`
	ValidityType   string `json:"validity_type"`
	DurationDays   *int   `json:"duration_days"`
	FixedExpiresAt string `json:"fixed_expires_at"`
	ClaimStartAt   string `json:"claim_start_at"`
	ClaimEndAt     string `json:"claim_end_at"`
	TargetAccount  string `json:"target_account"`
}

func (h Handler) createOffer(w http.ResponseWriter, r *http.Request) {
	var input packageInput
	if !decode(w, r, &input) {
		return
	}
	fixed, fixedOK := optionalTime(input.FixedExpiresAt)
	claimStart, startErr := time.Parse(time.RFC3339, input.ClaimStartAt)
	claimEnd, endErr := time.Parse(time.RFC3339, input.ClaimEndAt)
	if startErr != nil || endErr != nil || !fixedOK {
		write(w, 400, map[string]string{"error": application.ErrInvalidPackage.Error()})
		return
	}
	owner, _ := h.Owner(r)
	result, err := h.Service.CreateOffer(owner, domain.CreateOffer{Name: input.Name, TierCode: input.TierCode, ValidityType: input.ValidityType,
		DurationDays: input.DurationDays, FixedExpiresAt: fixed, ClaimStartAt: claimStart, ClaimEndAt: claimEnd,
		TargetAccount: input.TargetAccount})
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, application.ErrAdminRequired) {
			status = http.StatusForbidden
		}
		write(w, status, map[string]string{"error": err.Error()})
		return
	}
	write(w, http.StatusCreated, result)
}

func (h Handler) adminOffers(w http.ResponseWriter, r *http.Request) {
	filter := domain.AdminOfferFilter{
		Query: strings.TrimSpace(r.URL.Query().Get("query")), Status: strings.TrimSpace(r.URL.Query().Get("status")),
		TargetAccount: strings.TrimSpace(r.URL.Query().Get("target_account")),
		Limit:         parseInt(r.URL.Query().Get("limit"), 20), Offset: parseInt(r.URL.Query().Get("offset"), 0),
	}
	admin, _ := h.Owner(r)
	result, err := h.Service.ListAdminOffers(admin, filter)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	write(w, http.StatusOK, result)
}

func (h Handler) adminOffer(w http.ResponseWriter, r *http.Request) {
	admin, _ := h.Owner(r)
	result, err := h.Service.AdminOffer(admin, r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	write(w, http.StatusOK, result)
}

func (h Handler) offerClaims(w http.ResponseWriter, r *http.Request) {
	filter := domain.OfferClaimFilter{
		Query: strings.TrimSpace(r.URL.Query().Get("query")), State: strings.TrimSpace(r.URL.Query().Get("state")),
		Limit: parseInt(r.URL.Query().Get("limit"), 20), Offset: parseInt(r.URL.Query().Get("offset"), 0),
	}
	admin, _ := h.Owner(r)
	result, err := h.Service.ListOfferClaims(admin, r.PathValue("id"), filter)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	write(w, http.StatusOK, result)
}

func (h Handler) renameOffer(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &input) {
		return
	}
	admin, _ := h.Owner(r)
	result, err := h.Service.RenameOffer(admin, r.PathValue("id"), input.Name)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	write(w, http.StatusOK, result)
}

func (h Handler) withdrawOffer(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Reason string `json:"reason"`
	}
	if !decode(w, r, &input) {
		return
	}
	admin, _ := h.Owner(r)
	result, err := h.Service.WithdrawOffer(admin, r.PathValue("id"), input.Reason)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	write(w, http.StatusOK, result)
}

func (h Handler) adminEntitlements(w http.ResponseWriter, r *http.Request) {
	filter := domain.AdminEntitlementFilter{
		Query: strings.TrimSpace(r.URL.Query().Get("query")), Source: strings.TrimSpace(r.URL.Query().Get("source")),
		State: strings.TrimSpace(r.URL.Query().Get("state")), Limit: parseInt(r.URL.Query().Get("limit"), 20),
		Offset: parseInt(r.URL.Query().Get("offset"), 0),
	}
	admin, _ := h.Owner(r)
	result, err := h.Service.ListAdminEntitlements(admin, filter)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	write(w, http.StatusOK, result)
}

func (h Handler) grant(w http.ResponseWriter, r *http.Request) {
	var input packageInput
	if !decode(w, r, &input) {
		return
	}
	fixed, ok := optionalTime(input.FixedExpiresAt)
	if !ok {
		write(w, 400, map[string]string{"error": application.ErrInvalidPackage.Error()})
		return
	}
	owner, _ := h.Owner(r)
	result, err := h.Service.Grant(owner, domain.DirectGrant{TargetAccount: input.TargetAccount, TierCode: input.TierCode,
		ValidityType: input.ValidityType, DurationDays: input.DurationDays, FixedExpiresAt: fixed})
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, application.ErrAdminRequired) {
			status = http.StatusForbidden
		}
		write(w, status, map[string]string{"error": err.Error()})
		return
	}
	write(w, http.StatusCreated, result)
}

func (h Handler) bulkGrantEstimate(w http.ResponseWriter, r *http.Request) {
	admin, _ := h.Owner(r)
	count, err := h.Service.BulkGrantEstimate(admin)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	write(w, 200, map[string]int{"recipient_count": count})
}
func (h Handler) bulkGrant(w http.ResponseWriter, r *http.Request) {
	var input packageInput
	if !decode(w, r, &input) {
		return
	}
	fixed, ok := optionalTime(input.FixedExpiresAt)
	if !ok {
		writeServiceError(w, application.ErrInvalidPackage)
		return
	}
	admin, _ := h.Owner(r)
	result, err := h.Service.BulkGrant(admin, domain.BulkGrant{RequestID: input.RequestID, TierCode: input.TierCode, ValidityType: input.ValidityType, DurationDays: input.DurationDays, FixedExpiresAt: fixed})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	write(w, 201, result)
}
func (h Handler) quotaLedger(w http.ResponseWriter, r *http.Request) {
	owner, _ := h.Owner(r)
	result, err := h.Service.ListQuotaLedger(owner, parseInt(r.URL.Query().Get("limit"), 20), parseInt(r.URL.Query().Get("offset"), 0))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	write(w, 200, result)
}

func (h Handler) adminQuotaLedger(w http.ResponseWriter, r *http.Request) {
	admin, _ := h.Owner(r)
	result, err := h.Service.ListAdminQuotaLedger(admin, domain.AdminQuotaLedgerFilter{TargetAccount: strings.TrimSpace(r.URL.Query().Get("target_account")), GrantScope: strings.TrimSpace(r.URL.Query().Get("grant_scope")), Limit: parseInt(r.URL.Query().Get("limit"), 50), Offset: parseInt(r.URL.Query().Get("offset"), 0)})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	write(w, 200, result)
}
func (h Handler) quotaSettings(w http.ResponseWriter, r *http.Request) {
	admin, _ := h.Owner(r)
	result, err := h.Service.QuotaSettings(admin)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	write(w, 200, map[string]any{"settings": result})
}
func (h Handler) scheduleQuota(w http.ResponseWriter, r *http.Request) {
	var input struct {
		DailyLimit    int    `json:"daily_limit"`
		EffectiveMode string `json:"effective_mode"`
	}
	if !decode(w, r, &input) {
		return
	}
	admin, _ := h.Owner(r)
	result, err := h.Service.ScheduleDailyQuota(admin, input.DailyLimit, input.EffectiveMode)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	write(w, 200, result)
}
func (h Handler) grantQuota(w http.ResponseWriter, r *http.Request) {
	var input struct {
		TargetAccount string `json:"target_account"`
		Amount        int    `json:"amount"`
		Note          string `json:"note"`
	}
	if !decode(w, r, &input) {
		return
	}
	admin, _ := h.Owner(r)
	result, err := h.Service.GrantPermanentQuota(admin, domain.QuotaGrant{TargetAccount: input.TargetAccount, Amount: input.Amount, Note: input.Note})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	write(w, 201, result)
}
func (h Handler) bulkQuotaGrantEstimate(w http.ResponseWriter, r *http.Request) {
	admin, _ := h.Owner(r)
	count, err := h.Service.BulkQuotaGrantEstimate(admin)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	write(w, 200, map[string]int{"recipient_count": count})
}
func (h Handler) bulkGrantQuota(w http.ResponseWriter, r *http.Request) {
	var input struct {
		RequestID string `json:"request_id"`
		Amount    int    `json:"amount"`
		Note      string `json:"note"`
	}
	if !decode(w, r, &input) {
		return
	}
	admin, _ := h.Owner(r)
	result, err := h.Service.BulkGrantPermanentQuota(admin, domain.BulkQuotaGrant{RequestID: input.RequestID, Amount: input.Amount, Note: input.Note})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	write(w, 201, result)
}
func (h Handler) grantLongTerm(w http.ResponseWriter, r *http.Request) {
	var input struct {
		TargetAccount string `json:"target_account"`
		Note          string `json:"note"`
	}
	if !decode(w, r, &input) {
		return
	}
	admin, _ := h.Owner(r)
	result, err := h.Service.GrantLongTerm(admin, input.TargetAccount, input.Note)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	write(w, 201, result)
}
func (h Handler) listLongTerm(w http.ResponseWriter, r *http.Request) {
	admin, _ := h.Owner(r)
	result, err := h.Service.ListLongTerm(admin, domain.LongTermAuthorizationFilter{
		Query:  strings.TrimSpace(r.URL.Query().Get("query")),
		State:  strings.TrimSpace(r.URL.Query().Get("state")),
		Limit:  parseInt(r.URL.Query().Get("limit"), 50),
		Offset: parseInt(r.URL.Query().Get("offset"), 0),
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	write(w, 200, result)
}
func (h Handler) revokeLongTerm(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Reason string `json:"reason"`
	}
	if !decode(w, r, &input) {
		return
	}
	admin, _ := h.Owner(r)
	if err := h.Service.RevokeLongTerm(admin, r.PathValue("account"), input.Reason); err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(204)
}

func optionalTime(value string) (*time.Time, bool) {
	if value == "" {
		return nil, true
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil, false
	}
	return &parsed, true
}

func decode(w http.ResponseWriter, r *http.Request, target any) bool {
	return decodeWithLimit(w, r, target, 16*1024)
}

func decodeWithLimit(w http.ResponseWriter, r *http.Request, target any, limit int64) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	decoder.DisallowUnknownFields()
	if decoder.Decode(target) != nil || decoder.Decode(&struct{}{}) != io.EOF {
		write(w, 400, map[string]string{"error": "invalid request"})
		return false
	}
	return true
}

func (h Handler) guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := h.Owner(r); !ok {
			write(w, 401, map[string]string{"error": "请先登录平台账号"})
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
