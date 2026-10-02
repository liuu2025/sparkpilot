package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sparkpilot/server/internal/modules/subscription/application"
	"sparkpilot/server/internal/modules/subscription/domain"
	"time"
)

type Handler struct {
	Service *application.Service
	Owner   func(*http.Request) (string, bool)
}

func (h Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/subscription", h.guard(h.status))
	mux.HandleFunc("GET /api/v1/subscription/offers", h.guard(h.offers))
	mux.HandleFunc("POST /api/v1/subscription/offers/{id}/claim", h.guard(h.claim))
	mux.HandleFunc("POST /api/v1/admin/subscription/offers", h.guard(h.createOffer))
	mux.HandleFunc("POST /api/v1/admin/subscription/grants", h.guard(h.grant))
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
	Name           string `json:"name"`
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
	result, err := h.Service.CreateOffer(owner, domain.CreateOffer{Name: input.Name, ValidityType: input.ValidityType,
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
	result, err := h.Service.Grant(owner, domain.DirectGrant{TargetAccount: input.TargetAccount,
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
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024))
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
