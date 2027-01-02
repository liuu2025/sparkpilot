package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	emojisqlite "sparkpilot/server/internal/modules/emoji/adapters/sqlite"
	"sparkpilot/server/internal/modules/emoji/application"
	"sparkpilot/server/internal/modules/emoji/domain"
	"strconv"
)

type Handler struct {
	Service *application.Service
	Owner   func(*http.Request) (string, bool)
	Admin   func(*http.Request) (string, bool)
}

func (h Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/official-emojis", h.guard(h.listPublic))
	mux.HandleFunc("GET /api/v1/official-emojis/{id}/image", h.guard(h.image))
	mux.HandleFunc("GET /api/v1/admin/official-emojis", h.adminGuard(h.listAdmin))
	mux.HandleFunc("POST /api/v1/admin/official-emojis/sync", h.adminGuard(h.sync))
	mux.HandleFunc("PUT /api/v1/admin/official-emojis/{id}", h.adminGuard(h.update))
}

func (h Handler) listPublic(w http.ResponseWriter, _ *http.Request) {
	emojis, err := h.Service.ListPublic()
	if err != nil {
		write(w, http.StatusInternalServerError, map[string]string{"error": "无法读取官方表情列表"})
		return
	}
	write(w, http.StatusOK, map[string]any{"emojis": emojis})
}

func (h Handler) image(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		write(w, http.StatusBadRequest, map[string]string{"error": "invalid emoji id"})
		return
	}
	data, contentType, err := h.Service.ReadImage(id)
	if err != nil {
		if errors.Is(err, emojisqlite.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
			http.NotFound(w, r)
			return
		}
		write(w, http.StatusInternalServerError, map[string]string{"error": "无法读取表情图片"})
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = w.Write(data)
}

func (h Handler) listAdmin(w http.ResponseWriter, _ *http.Request) {
	emojis, syncState, accounts, err := h.Service.ListAdmin()
	if err != nil {
		write(w, http.StatusInternalServerError, map[string]string{"error": "无法读取官方表情管理列表"})
		return
	}
	write(w, http.StatusOK, map[string]any{
		"emojis":        emojis,
		"sync_state":    syncState,
		"sync_accounts": accounts,
	})
}

func (h Handler) sync(w http.ResponseWriter, r *http.Request) {
	var input struct {
		DouyinUID string `json:"douyin_uid"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&input); err != nil && !errors.Is(err, io.EOF) {
			write(w, http.StatusBadRequest, map[string]string{"error": "请求格式无效"})
			return
		}
	}
	adminID, _ := h.Admin(r)
	state, err := h.Service.StartSync(adminID, input.DouyinUID)
	if err != nil {
		switch {
		case errors.Is(err, application.ErrSyncActive), errors.Is(err, application.ErrNoSyncAccount):
			write(w, http.StatusConflict, map[string]string{"error": err.Error()})
		default:
			write(w, http.StatusInternalServerError, map[string]string{"error": "无法启动官方表情同步"})
		}
		return
	}
	write(w, http.StatusAccepted, map[string]any{"sync_state": state})
}

func (h Handler) update(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		write(w, http.StatusBadRequest, map[string]string{"error": "invalid emoji id"})
		return
	}
	var input domain.UpdateEmojiInput
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&input); err != nil || (input.Enabled == nil && input.SortOrder == nil) {
		write(w, http.StatusBadRequest, map[string]string{"error": "请求参数无效"})
		return
	}
	adminID, _ := h.Admin(r)
	item, err := h.Service.Update(id, input, adminID)
	if err != nil {
		if errors.Is(err, emojisqlite.ErrNotFound) {
			write(w, http.StatusNotFound, map[string]string{"error": "表情不存在"})
			return
		}
		write(w, http.StatusInternalServerError, map[string]string{"error": "无法更新官方表情"})
		return
	}
	write(w, http.StatusOK, item)
}

func (h Handler) guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h.Owner == nil {
			write(w, http.StatusUnauthorized, map[string]string{"error": "请先登录平台账号"})
			return
		}
		if _, ok := h.Owner(r); !ok {
			write(w, http.StatusUnauthorized, map[string]string{"error": "请先登录平台账号"})
			return
		}
		next(w, r)
	}
}

func (h Handler) adminGuard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h.Admin == nil {
			write(w, http.StatusForbidden, map[string]string{"error": "需要管理员权限"})
			return
		}
		if _, ok := h.Admin(r); !ok {
			write(w, http.StatusForbidden, map[string]string{"error": "需要管理员权限"})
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
