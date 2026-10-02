package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"sparkpilot/server/internal/modules/identity/application"
	"sparkpilot/server/internal/modules/identity/domain"
	"strconv"
	"strings"
)

func (h Handler) listUsers(w http.ResponseWriter, r *http.Request) {
	filter := domain.UserFilter{
		Query: strings.TrimSpace(r.URL.Query().Get("query")), Role: r.URL.Query().Get("role"),
		Status: r.URL.Query().Get("status"), Limit: queryInt(r.URL.Query().Get("limit"), 20), Offset: queryInt(r.URL.Query().Get("offset"), 0),
	}
	if filter.Limit < 1 || filter.Limit > 100 || filter.Offset < 0 ||
		(filter.Role != "" && filter.Role != "admin" && filter.Role != "user") ||
		(filter.Status != "" && filter.Status != "active" && filter.Status != "disabled" && filter.Status != "cancelled") {
		reply(w, http.StatusBadRequest, map[string]string{"error": "invalid user filter"})
		return
	}
	adminID, _ := h.Admin(r)
	page, err := h.Service.ListUsers(adminID, filter)
	if err != nil {
		reply(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}
	reply(w, http.StatusOK, page)
}

func (h Handler) setUserStatus(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || (input.Status != "active" && input.Status != "disabled") || len(input.Reason) > 500 {
		reply(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	adminID, _ := h.Admin(r)
	err := h.Service.SetUserStatus(adminID, r.PathValue("account"), input.Status, input.Reason)
	if err != nil {
		switch {
		case errors.Is(err, application.ErrUserNotFound):
			reply(w, http.StatusNotFound, map[string]string{"error": "平台账号不存在"})
		case errors.Is(err, application.ErrInvalidAccountState):
			reply(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		default:
			reply(w, http.StatusConflict, map[string]string{"error": err.Error()})
		}
		return
	}
	reply(w, http.StatusOK, map[string]string{"account": r.PathValue("account"), "status": input.Status})
}

func queryInt(value string, fallback int) int {
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return -1
	}
	return parsed
}
