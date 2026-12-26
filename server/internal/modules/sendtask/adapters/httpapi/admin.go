package httpapi

import (
	"net/http"
	"sparkpilot/server/internal/modules/sendtask/domain"
	"strconv"
	"time"
)

func (h Handler) listAll(w http.ResponseWriter, r *http.Request) {
	filter := domain.RunFilter{
		OwnerAccount: r.URL.Query().Get("owner_account"), DouyinUID: r.URL.Query().Get("douyin_uid"),
		Status: r.URL.Query().Get("status"), Source: r.URL.Query().Get("source"),
		Limit: adminInt(r.URL.Query().Get("limit"), 20), Offset: adminInt(r.URL.Query().Get("offset"), 0),
	}
	var err error
	if value := r.URL.Query().Get("created_from"); value != "" {
		filter.CreatedFrom, err = adminTime(value)
	}
	if err == nil {
		if value := r.URL.Query().Get("created_to"); value != "" {
			filter.CreatedTo, err = adminTime(value)
		}
	}
	if err != nil || filter.Limit < 1 || filter.Limit > 100 || filter.Offset < 0 ||
		(filter.Source != "" && filter.Source != "scheduled" && filter.Source != "test" && filter.Source != "dry_run") ||
		(filter.Status != "" && filter.Status != "created" && filter.Status != "initializing" && filter.Status != "running_fast_scan" && filter.Status != "running_precise_fallback" && filter.Status != "recovering" && filter.Status != "completed" && filter.Status != "completed_recovered" && filter.Status != "completed_with_errors" && filter.Status != "aborted") {
		write(w, http.StatusBadRequest, map[string]string{"error": "invalid run filter"})
		return
	}
	adminID, _ := h.Admin(r)
	page, err := h.Service.ListAll(adminID, filter)
	if err != nil {
		write(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}
	write(w, http.StatusOK, page)
}

func (h Handler) getAll(w http.ResponseWriter, r *http.Request) {
	adminID, _ := h.Admin(r)
	id := r.PathValue("id")
	var run domain.Run
	var err error
	if r.URL.Query().Get("include_targets") == "false" {
		run, err = h.Service.GetMetadata(adminID, true, id)
	} else {
		run, err = h.Service.GetAll(adminID, id)
	}
	if err != nil {
		write(w, http.StatusNotFound, map[string]string{"error": "automation run not found"})
		return
	}
	write(w, http.StatusOK, run)
}

func adminTime(value string) (*time.Time, error) {
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

func adminInt(value string, fallback int) int {
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return -1
	}
	return parsed
}
