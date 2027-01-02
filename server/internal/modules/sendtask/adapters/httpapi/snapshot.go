package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	sendtasksqlite "sparkpilot/server/internal/modules/sendtask/adapters/sqlite"
	"sparkpilot/server/internal/modules/sendtask/application"
	"sparkpilot/server/internal/modules/sendtask/domain"
)

func (h Handler) getSnapshot(w http.ResponseWriter, r *http.Request) {
	owner, _ := h.Owner(r)
	uid := r.PathValue("uid")
	snapshot, err := h.Service.GetSnapshot(owner, uid)
	if err != nil {
		writeSnapshotError(w, err)
		return
	}
	write(w, http.StatusOK, snapshot)
}

func (h Handler) syncSnapshot(w http.ResponseWriter, r *http.Request) {
	owner, _ := h.Owner(r)
	uid := r.PathValue("uid")
	snapshot, err := h.Service.StartSnapshotSync(owner, uid)
	if err != nil {
		writeSnapshotError(w, err)
		return
	}
	write(w, http.StatusAccepted, snapshot)
}

func (h Handler) updateSnapshotSelection(w http.ResponseWriter, r *http.Request) {
	var input domain.SnapshotSelectionUpdate
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		write(w, http.StatusBadRequest, map[string]string{"error": "请求格式无效"})
		return
	}
	owner, _ := h.Owner(r)
	uid := r.PathValue("uid")
	snapshot, err := h.Service.UpdateSnapshotSelection(owner, uid, input)
	if err != nil {
		writeSnapshotError(w, err)
		return
	}
	write(w, http.StatusOK, snapshot)
}

func (h Handler) updateSnapshotTargetContents(w http.ResponseWriter, r *http.Request) {
	var input domain.SnapshotTargetsContentUpdate
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		write(w, http.StatusBadRequest, map[string]string{"error": "请求格式无效"})
		return
	}
	owner, _ := h.Owner(r)
	uid := r.PathValue("uid")
	snapshot, err := h.Service.UpdateSnapshotTargetContents(owner, uid, input)
	if err != nil {
		writeSnapshotError(w, err)
		return
	}
	write(w, http.StatusOK, snapshot)
}

func (h Handler) getAdminSnapshot(w http.ResponseWriter, r *http.Request) {
	adminID, _ := h.Admin(r)
	uid := r.PathValue("uid")
	snapshot, err := h.Service.GetAdminSnapshot(adminID, uid)
	if err != nil {
		writeSnapshotError(w, err)
		return
	}
	write(w, http.StatusOK, snapshot)
}

func (h Handler) syncAdminSnapshot(w http.ResponseWriter, r *http.Request) {
	adminID, _ := h.Admin(r)
	uid := r.PathValue("uid")
	snapshot, err := h.Service.StartAdminSnapshotSync(adminID, uid)
	if err != nil {
		writeSnapshotError(w, err)
		return
	}
	write(w, http.StatusAccepted, snapshot)
}

func writeSnapshotError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, application.ErrAccountNotFound), errors.Is(err, sendtasksqlite.ErrSnapshotBindingNotFound):
		write(w, http.StatusNotFound, map[string]string{"error": "抖音账号不存在或无权访问"})
	case errors.Is(err, application.ErrCredentialInvalid), errors.Is(err, application.ErrCredentialMismatch),
		errors.Is(err, application.ErrCredentialChecking), errors.Is(err, application.ErrSnapshotSyncActive):
		write(w, http.StatusConflict, map[string]string{"error": err.Error()})
	case errors.Is(err, application.ErrSnapshotInvalidMode), errors.Is(err, application.ErrSnapshotInvalidKey),
		errors.Is(err, sendtasksqlite.ErrSnapshotInvalidKey), errors.Is(err, application.ErrSnapshotInvalidContent):
		write(w, http.StatusBadRequest, map[string]string{"error": "目标模式或会话选项无效"})
	case errors.Is(err, application.ErrSnapshotUnavailable):
		write(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
	default:
		msg := err.Error()
		if msg == "自定义文本消息不能为空" || msg == "消息时间格式无效" || msg == "请选择一个可用的官方表情" ||
			msg == "该表情已停用，请重选" || msg == "该表情已下架或不可用，请重选" || msg == "未找到该官方表情，请重选" {
			write(w, http.StatusBadRequest, map[string]string{"error": msg})
			return
		}
		write(w, http.StatusInternalServerError, map[string]string{"error": "无法处理会话快照请求"})
	}
}
