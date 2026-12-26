package httpapi

import (
	"errors"
	"net/http"
	"sparkpilot/server/internal/modules/sendtask/domain"
)

func reportFilter(r *http.Request) (domain.RunFilter, error) {
	q := r.URL.Query()
	f := domain.RunFilter{Query: q.Get("query"), Method: q.Get("method"), HasFailures: q.Get("has_failures") == "true",
		OwnerAccount: q.Get("owner_account"), DouyinUID: q.Get("douyin_uid"), Status: q.Get("status"), Source: q.Get("source"), Limit: adminInt(q.Get("limit"), 20), Offset: adminInt(q.Get("offset"), 0)}
	var err error
	if q.Get("created_from") != "" {
		f.CreatedFrom, err = adminTime(q.Get("created_from"))
		if err != nil {
			return f, err
		}
	}
	if q.Get("created_to") != "" {
		f.CreatedTo, err = adminTime(q.Get("created_to"))
		if err != nil {
			return f, err
		}
	}
	if f.Limit < 1 || f.Limit > 100 || f.Offset < 0 || len(f.Query) > 200 ||
		(f.CreatedFrom != nil && f.CreatedTo != nil && !f.CreatedTo.After(*f.CreatedFrom)) ||
		!allowedValue(f.Status, "", "created", "initializing", "running_fast_scan", "running_precise_fallback", "recovering", "completed", "completed_recovered", "completed_with_errors", "aborted") ||
		!allowedValue(f.Source, "", "scheduled", "test", "dry_run") || !allowedValue(f.Method, "", "fast_scan", "precise_fallback", "direct_open", "scroll_click_fallback") || !allowedValue(q.Get("has_failures"), "", "true", "false") {
		return f, errors.New("invalid run filter")
	}
	return f, nil
}
func allowedValue(value string, values ...string) bool {
	for _, v := range values {
		if value == v {
			return true
		}
	}
	return false
}

func (h Handler) reportList(admin bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f, err := reportFilter(r)
		if err != nil || (!admin && (f.DouyinUID == "" || f.Source == "dry_run")) {
			write(w, 400, map[string]string{"error": "筛选条件或分页参数无效"})
			return
		}
		viewer, _ := h.Owner(r)
		if admin {
			viewer, _ = h.Admin(r)
		}
		page, err := h.Service.QueryRuns(viewer, admin, f)
		if err != nil {
			write(w, 500, map[string]string{"error": "无法读取运行记录"})
			return
		}
		write(w, 200, page)
	}
}
func (h Handler) reportSummary(admin bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f, err := reportFilter(r)
		if err != nil || (!admin && (f.DouyinUID == "" || f.Source == "dry_run")) {
			write(w, 400, map[string]string{"error": "筛选条件无效"})
			return
		}
		viewer, _ := h.Owner(r)
		if admin {
			viewer, _ = h.Admin(r)
		}
		result, err := h.Service.SummarizeRuns(viewer, admin, f)
		if err != nil {
			write(w, 500, map[string]string{"error": "无法读取运行统计"})
			return
		}
		write(w, 200, result)
	}
}
func (h Handler) reportTargets(admin bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		limit, offset := adminInt(q.Get("limit"), 30), adminInt(q.Get("offset"), 0)
		if limit < 1 || limit > 100 || offset < 0 || !allowedValue(q.Get("group"), "", "success", "failed", "unknown", "pending", "skipped") {
			write(w, 400, map[string]string{"error": "目标筛选或分页参数无效"})
			return
		}
		viewer, _ := h.Owner(r)
		if admin {
			viewer, _ = h.Admin(r)
		}
		result, err := h.Service.Targets(viewer, admin, r.PathValue("id"), q.Get("group"), limit, offset)
		if err != nil {
			write(w, 404, map[string]string{"error": "记录不存在或无权访问"})
			return
		}
		write(w, 200, result)
	}
}
