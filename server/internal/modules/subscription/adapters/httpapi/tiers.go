package httpapi

import (
	"net/http"
	"sparkpilot/server/internal/modules/subscription/domain"
	"strings"
)

func (h Handler) planTiers(w http.ResponseWriter, _ *http.Request) {
	tiers, err := h.Service.ListPlanTiers()
	if err != nil {
		writeServiceError(w, err)
		return
	}
	write(w, http.StatusOK, map[string]any{"tiers": tiers})
}

func (h Handler) adminPlanTiers(w http.ResponseWriter, r *http.Request) {
	admin, _ := h.Owner(r)
	tiers, err := h.Service.ListAdminPlanTiers(admin)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	write(w, http.StatusOK, map[string]any{"tiers": tiers})
}

func (h Handler) createPlanTier(w http.ResponseWriter, r *http.Request) {
	var in struct {
		TierCode           string `json:"tier_code"`
		DisplayName        string `json:"display_name"`
		DailyTargetLimit   int    `json:"daily_target_limit"`
		DailyScheduledRuns int    `json:"daily_scheduled_runs"`
		MaxDouyinAccounts  int    `json:"max_douyin_accounts"`
		QueuePriority      int    `json:"queue_priority"`
		SortOrder          int    `json:"sort_order"`
	}
	if !decode(w, r, &in) {
		return
	}
	admin, _ := h.Owner(r)
	created, err := h.Service.CreatePlanTier(admin, domain.PlanTierCreate{
		TierCode:           strings.TrimSpace(in.TierCode),
		DisplayName:        strings.TrimSpace(in.DisplayName),
		DailyTargetLimit:   in.DailyTargetLimit,
		DailyScheduledRuns: in.DailyScheduledRuns,
		MaxDouyinAccounts:  in.MaxDouyinAccounts,
		QueuePriority:      in.QueuePriority,
		SortOrder:          in.SortOrder,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	write(w, http.StatusCreated, created)
}

func (h Handler) updatePlanTier(w http.ResponseWriter, r *http.Request) {
	var in struct {
		DisplayName        string `json:"display_name"`
		DailyTargetLimit   int    `json:"daily_target_limit"`
		DailyScheduledRuns int    `json:"daily_scheduled_runs"`
		MaxDouyinAccounts  int    `json:"max_douyin_accounts"`
		QueuePriority      int    `json:"queue_priority"`
		Enabled            *bool  `json:"enabled"`
		SortOrder          *int   `json:"sort_order"`
		EffectiveMode      string `json:"effective_mode"`
	}
	if !decode(w, r, &in) {
		return
	}
	admin, _ := h.Owner(r)
	updated, err := h.Service.UpdatePlanTier(admin, strings.TrimSpace(r.PathValue("tier")), domain.PlanTierUpdate{
		DisplayName:        strings.TrimSpace(in.DisplayName),
		DailyTargetLimit:   in.DailyTargetLimit,
		DailyScheduledRuns: in.DailyScheduledRuns,
		MaxDouyinAccounts:  in.MaxDouyinAccounts,
		QueuePriority:      in.QueuePriority,
		Enabled:            in.Enabled,
		SortOrder:          in.SortOrder,
		EffectiveMode:      strings.TrimSpace(in.EffectiveMode),
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	write(w, http.StatusOK, updated)
}

func (h Handler) deletePlanTier(w http.ResponseWriter, r *http.Request) {
	admin, _ := h.Owner(r)
	if err := h.Service.DeletePlanTier(admin, strings.TrimSpace(r.PathValue("tier"))); err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
