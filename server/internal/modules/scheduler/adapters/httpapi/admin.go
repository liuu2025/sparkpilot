package httpapi

import (
	"net/http"
	"sparkpilot/server/internal/modules/scheduler/domain"
	"strconv"
	"time"
)

func (h Handler) getAllJob(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		write(w, http.StatusBadRequest, map[string]string{"error": "invalid job id"})
		return
	}
	adminID, _ := h.Admin(r)
	job, err := h.Scheduler.GetAllJob(adminID, id)
	if err != nil {
		write(w, http.StatusNotFound, map[string]string{"error": "execution job not found"})
		return
	}
	write(w, http.StatusOK, job)
}

func (h Handler) listAllJobs(w http.ResponseWriter, r *http.Request) {
	filter := domain.JobFilter{
		OwnerAccount: r.URL.Query().Get("owner_account"), DouyinUID: r.URL.Query().Get("douyin_uid"),
		Status: r.URL.Query().Get("status"), Source: r.URL.Query().Get("source"),
		Limit: parseInt(r.URL.Query().Get("limit"), 20), Offset: parseInt(r.URL.Query().Get("offset"), 0),
	}
	var err error
	if value := r.URL.Query().Get("created_from"); value != "" {
		filter.CreatedFrom, err = parseRFC3339(value)
	}
	if err == nil {
		if value := r.URL.Query().Get("created_to"); value != "" {
			filter.CreatedTo, err = parseRFC3339(value)
		}
	}
	if err != nil || filter.Limit < 1 || filter.Limit > 100 || filter.Offset < 0 ||
		(filter.Status != "" && !oneOf(filter.Status, "queued", "running", "completed", "cancelled")) ||
		(filter.Source != "" && !oneOf(filter.Source, "scheduled", "test")) {
		write(w, http.StatusBadRequest, map[string]string{"error": "invalid job filter"})
		return
	}
	adminID, _ := h.Admin(r)
	page, err := h.Scheduler.ListAllJobs(adminID, filter)
	if err != nil {
		write(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}
	write(w, http.StatusOK, page)
}

func parseRFC3339(value string) (*time.Time, error) {
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}
