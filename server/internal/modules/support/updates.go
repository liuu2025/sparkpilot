package support

import (
	"database/sql"
	"net/http"
	"time"
)

type contactQuerier interface {
	Query(string, ...any) (*sql.Rows, error)
	QueryRow(string, ...any) *sql.Row
}

type updates struct {
	Revision     int64 `json:"revision"`
	SeenRevision int64 `json:"seen_revision"`
	Unread       bool  `json:"unread"`
}

func updateState(q contactQuerier, owner string) (updates, error) {
	var value updates
	err := q.QueryRow(`SELECT COALESCE((SELECT MAX(content_revision) FROM support_contacts WHERE visible=1),0),
	  COALESCE((SELECT r.revision FROM support_reads r WHERE r.owner_user_id=u.id AND r.owner_lifecycle_no=u.account_lifecycle_no),0)
	  FROM platform_users u WHERE u.id=? AND u.status='active' AND u.cancelled_at IS NULL`, owner).Scan(&value.Revision, &value.SeenRevision)
	value.Unread = value.Revision > value.SeenRevision
	return value, err
}

func (h handler) getUpdates(w http.ResponseWriter, r *http.Request) {
	owner, _ := h.owner(r)
	value, err := updateState(h.db, owner)
	if err != nil {
		write(w, 500, map[string]string{"error": "无法读取帮助更新状态"})
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	write(w, 200, value)
}

func (h handler) markRead(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Revision int64 `json:"revision"`
	}
	if !decode(w, r, &input) {
		return
	}
	owner, _ := h.owner(r)
	tx, err := h.db.Begin()
	if err != nil {
		write(w, 500, map[string]string{"error": "无法保存已读状态"})
		return
	}
	defer tx.Rollback()
	var latest int64
	if err = tx.QueryRow(`SELECT value FROM support_revision WHERE id=1`).Scan(&latest); err != nil {
		write(w, 500, map[string]string{"error": "无法读取帮助版本"})
		return
	}
	if input.Revision < 0 || input.Revision > latest {
		write(w, 400, map[string]string{"error": "帮助内容版本无效"})
		return
	}
	_, err = tx.Exec(`INSERT INTO support_reads(owner_user_id,owner_lifecycle_no,revision,updated_at)
	  SELECT id,account_lifecycle_no,?,? FROM platform_users WHERE id=? AND status='active' AND cancelled_at IS NULL
	  ON CONFLICT(owner_user_id,owner_lifecycle_no) DO UPDATE SET revision=MAX(revision,excluded.revision),updated_at=excluded.updated_at`, input.Revision, time.Now().UnixMilli(), owner)
	if err != nil {
		write(w, 500, map[string]string{"error": "无法保存已读状态"})
		return
	}
	value, err := updateState(tx, owner)
	if err != nil {
		write(w, 500, map[string]string{"error": "无法读取已读状态"})
		return
	}
	if err = tx.Commit(); err != nil {
		write(w, 500, map[string]string{"error": "无法保存已读状态"})
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	write(w, 200, value)
}
