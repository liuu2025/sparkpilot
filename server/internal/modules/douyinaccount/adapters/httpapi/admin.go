package httpapi

import (
	"net/http"
	"sparkpilot/server/internal/modules/douyinaccount/domain"
	"strconv"
	"strings"
)

func (h Handler) adminAccounts(w http.ResponseWriter, r *http.Request) {
	filter := domain.AccountFilter{
		Query: strings.TrimSpace(r.URL.Query().Get("query")), OwnerAccount: r.URL.Query().Get("owner_account"), CredentialStatus: r.URL.Query().Get("credential_status"),
		Limit: parseAdminInt(r.URL.Query().Get("limit"), 20), Offset: parseAdminInt(r.URL.Query().Get("offset"), 0),
	}
	if value := r.URL.Query().Get("automatic_sending_enabled"); value != "" {
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			write(w, http.StatusBadRequest, map[string]string{"error": "invalid automatic_sending_enabled"})
			return
		}
		filter.Automatic = &parsed
	}
	if filter.Limit < 1 || filter.Limit > 100 || filter.Offset < 0 ||
		(filter.CredentialStatus != "" && filter.CredentialStatus != "unchecked" && filter.CredentialStatus != "valid" && filter.CredentialStatus != "invalid" && filter.CredentialStatus != "mismatch" && filter.CredentialStatus != "unknown" && filter.CredentialStatus != "checking") {
		write(w, http.StatusBadRequest, map[string]string{"error": "invalid account filter"})
		return
	}
	adminID, _ := h.Admin(r)
	page, err := h.Accounts.ListAll(adminID, filter)
	if err != nil {
		write(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}
	write(w, http.StatusOK, page)
}

func (h Handler) adminBindings(w http.ResponseWriter, r *http.Request) {
	filter := domain.BindingFilter{
		OwnerAccount: strings.TrimSpace(r.URL.Query().Get("owner_account")),
		DouyinUID:    strings.TrimSpace(r.URL.Query().Get("douyin_uid")),
		Limit:        parseAdminInt(r.URL.Query().Get("limit"), 20),
		Offset:       parseAdminInt(r.URL.Query().Get("offset"), 0),
	}
	if filter.Limit < 1 || filter.Limit > 100 || filter.Offset < 0 {
		write(w, http.StatusBadRequest, map[string]string{"error": "invalid binding filter"})
		return
	}
	adminID, _ := h.Admin(r)
	page, err := h.Accounts.ListBindings(adminID, filter)
	if err != nil {
		write(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}
	write(w, http.StatusOK, page)
}

func parseAdminInt(value string, fallback int) int {
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return -1
	}
	return parsed
}
