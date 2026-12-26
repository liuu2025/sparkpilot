package support

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const maxImageBytes = 2 << 20

type Field struct {
	ID          int64  `json:"id,omitempty"`
	Label       string `json:"label"`
	Value       string `json:"value"`
	ButtonLabel string `json:"button_label"`
}
type Contact struct {
	ContentRevision int64   `json:"content_revision"`
	ID              int64   `json:"id"`
	Kind            string  `json:"kind"`
	Title           string  `json:"title"`
	Summary         string  `json:"summary"`
	Description     string  `json:"description"`
	Visible         bool    `json:"visible"`
	HasImage        bool    `json:"has_image"`
	ImageVersion    int64   `json:"image_version"`
	Fields          []Field `json:"fields"`
}
type input struct {
	Kind        string  `json:"kind"`
	Title       string  `json:"title"`
	Summary     string  `json:"summary"`
	Description string  `json:"description"`
	Visible     bool    `json:"visible"`
	Fields      []Field `json:"fields"`
}
type handler struct {
	db           *sql.DB
	owner, admin func(*http.Request) (string, bool)
}

func Register(mux *http.ServeMux, db *sql.DB, owner, admin func(*http.Request) (string, bool)) {
	h := handler{db: db, owner: owner, admin: admin}
	mux.HandleFunc("GET /api/v1/support/contacts", h.user(h.listVisible))
	mux.HandleFunc("GET /api/v1/support/updates", h.user(h.getUpdates))
	mux.HandleFunc("POST /api/v1/support/read", h.user(h.markRead))
	mux.HandleFunc("GET /api/v1/support/contacts/{id}/image", h.user(h.image))
	mux.HandleFunc("GET /api/v1/admin/support/contacts", h.administrator(h.listAll))
	mux.HandleFunc("POST /api/v1/admin/support/contacts", h.administrator(h.create))
	mux.HandleFunc("PUT /api/v1/admin/support/contacts/{id}", h.administrator(h.update))
	mux.HandleFunc("PUT /api/v1/admin/support/contacts/{id}/image", h.administrator(h.putImage))
	mux.HandleFunc("DELETE /api/v1/admin/support/contacts/{id}/image", h.administrator(h.deleteImage))
	mux.HandleFunc("POST /api/v1/admin/support/contacts/{id}/move", h.administrator(h.move))
}
func (h handler) user(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := h.owner(r); !ok {
			write(w, 401, map[string]string{"error": "请先登录平台账号"})
			return
		}
		next(w, r)
	}
}
func (h handler) administrator(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := h.admin(r); !ok {
			write(w, 403, map[string]string{"error": "需要管理员权限"})
			return
		}
		next(w, r)
	}
}
func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func contactID(r *http.Request) (int64, error) { return strconv.ParseInt(r.PathValue("id"), 10, 64) }
func valid(in input) bool {
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" || len([]rune(in.Title)) > 100 || len([]rune(in.Summary)) > 200 || len([]rune(in.Description)) > 2000 {
		return false
	}
	switch in.Kind {
	case "qq_group", "wechat_group", "official_account", "other":
	default:
		return false
	}
	if len(in.Fields) > 10 {
		return false
	}
	for _, f := range in.Fields {
		if strings.TrimSpace(f.Label) == "" || strings.TrimSpace(f.Value) == "" || len([]rune(f.Label)) > 50 || len([]rune(f.Value)) > 500 || len([]rune(f.ButtonLabel)) > 50 {
			return false
		}
	}
	return true
}
func (h handler) query(visibleOnly bool) ([]Contact, error) {
	return queryContacts(h.db, visibleOnly)
}

func queryContacts(q contactQuerier, visibleOnly bool) ([]Contact, error) {
	condition := ""
	if visibleOnly {
		condition = " WHERE visible=1"
	}
	rows, err := q.Query(`SELECT id,kind,title,summary,description,visible,image_data IS NOT NULL,updated_at,content_revision FROM support_contacts` + condition + ` ORDER BY sort_order,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Contact{}
	for rows.Next() {
		var c Contact
		if err = rows.Scan(&c.ID, &c.Kind, &c.Title, &c.Summary, &c.Description, &c.Visible, &c.HasImage, &c.ImageVersion, &c.ContentRevision); err != nil {
			return nil, err
		}
		c.Fields = []Field{}
		out = append(out, c)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	for index := range out {
		fr, err := q.Query(`SELECT id,label,value,button_label FROM support_contact_fields WHERE contact_id=? ORDER BY sort_order,id`, out[index].ID)
		if err != nil {
			return nil, err
		}
		for fr.Next() {
			var f Field
			if err = fr.Scan(&f.ID, &f.Label, &f.Value, &f.ButtonLabel); err != nil {
				fr.Close()
				return nil, err
			}
			out[index].Fields = append(out[index].Fields, f)
		}
		fr.Close()
	}
	return out, nil
}
func (h handler) listVisible(w http.ResponseWriter, r *http.Request) {
	owner, _ := h.owner(r)
	tx, err := h.db.Begin()
	if err != nil {
		write(w, 500, map[string]string{"error": "无法读取联系方式"})
		return
	}
	defer tx.Rollback()
	v, err := queryContacts(tx, true)
	if err != nil {
		write(w, 500, map[string]string{"error": "无法读取联系方式"})
		return
	}
	state, err := updateState(tx, owner)
	if err != nil {
		write(w, 500, map[string]string{"error": "无法读取帮助版本"})
		return
	}
	if err = tx.Commit(); err != nil {
		write(w, 500, map[string]string{"error": "无法读取联系方式"})
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	write(w, 200, map[string]any{"contacts": v, "revision": state.Revision, "seen_revision": state.SeenRevision, "unread": state.Unread})
}
func (h handler) listAll(w http.ResponseWriter, r *http.Request) {
	v, err := h.query(false)
	if err != nil {
		write(w, 500, map[string]string{"error": "无法读取联系方式"})
		return
	}
	write(w, 200, map[string]any{"contacts": v})
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(&struct{}{}) != io.EOF {
		write(w, 400, map[string]string{"error": "联系方式参数无效"})
		return false
	}
	return true
}
func (h handler) saveFields(tx *sql.Tx, id int64, fields []Field) error {
	// Do not delete/reinsert identical fields: that would publish a false update.
	rows, err := tx.Query(`SELECT label,value,button_label FROM support_contact_fields WHERE contact_id=? ORDER BY sort_order,id`, id)
	if err != nil {
		return err
	}
	var existing []Field
	for rows.Next() {
		var field Field
		if err = rows.Scan(&field.Label, &field.Value, &field.ButtonLabel); err != nil {
			rows.Close()
			return err
		}
		existing = append(existing, field)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	same := len(existing) == len(fields)
	for i := range fields {
		button := strings.TrimSpace(fields[i].ButtonLabel)
		if button == "" {
			button = "复制"
		}
		if i >= len(existing) || existing[i].Label != strings.TrimSpace(fields[i].Label) || existing[i].Value != strings.TrimSpace(fields[i].Value) || existing[i].ButtonLabel != button {
			same = false
			break
		}
	}
	if same {
		return nil
	}
	if _, err := tx.Exec(`DELETE FROM support_contact_fields WHERE contact_id=?`, id); err != nil {
		return err
	}
	for i, f := range fields {
		button := strings.TrimSpace(f.ButtonLabel)
		if button == "" {
			button = "复制"
		}
		if _, err := tx.Exec(`INSERT INTO support_contact_fields(contact_id,label,value,button_label,sort_order) VALUES(?,?,?,?,?)`, id, strings.TrimSpace(f.Label), strings.TrimSpace(f.Value), button, (i+1)*10); err != nil {
			return err
		}
	}
	return nil
}
func (h handler) create(w http.ResponseWriter, r *http.Request) {
	var in input
	if !decode(w, r, &in) {
		return
	}
	if !valid(in) {
		write(w, 400, map[string]string{"error": "联系方式参数无效"})
		return
	}
	admin, _ := h.admin(r)
	tx, err := h.db.Begin()
	if err != nil {
		write(w, 500, map[string]string{"error": "保存失败"})
		return
	}
	defer tx.Rollback()
	var order int
	_ = tx.QueryRow(`SELECT COALESCE(MAX(sort_order),0)+10 FROM support_contacts`).Scan(&order)
	now := time.Now().UTC().UnixMilli()
	res, err := tx.Exec(`INSERT INTO support_contacts(kind,title,summary,description,visible,sort_order,created_by,updated_by,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?)`, in.Kind, strings.TrimSpace(in.Title), strings.TrimSpace(in.Summary), strings.TrimSpace(in.Description), in.Visible, order, admin, admin, now, now)
	var createdID int64
	if err == nil {
		createdID, _ = res.LastInsertId()
		err = h.saveFields(tx, createdID, in.Fields)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		write(w, 500, map[string]string{"error": "保存失败"})
		return
	}
	write(w, 201, map[string]any{"status": "created", "id": createdID})
}
func (h handler) update(w http.ResponseWriter, r *http.Request) {
	id, err := contactID(r)
	if err != nil {
		write(w, 400, map[string]string{"error": "联系方式参数无效"})
		return
	}
	var in input
	if !decode(w, r, &in) {
		return
	}
	if !valid(in) {
		write(w, 400, map[string]string{"error": "联系方式参数无效"})
		return
	}
	admin, _ := h.admin(r)
	tx, err := h.db.Begin()
	if err != nil {
		write(w, 500, map[string]string{"error": "保存失败"})
		return
	}
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE support_contacts SET kind=?,title=?,summary=?,description=?,visible=?,updated_by=?,updated_at=? WHERE id=?`, in.Kind, strings.TrimSpace(in.Title), strings.TrimSpace(in.Summary), strings.TrimSpace(in.Description), in.Visible, admin, time.Now().UTC().UnixMilli(), id)
	if err == nil {
		n, _ := res.RowsAffected()
		if n == 0 {
			err = sql.ErrNoRows
		}
	}
	if err == nil {
		err = h.saveFields(tx, id, in.Fields)
	}
	if err == nil {
		err = tx.Commit()
	}
	if errors.Is(err, sql.ErrNoRows) {
		write(w, 404, map[string]string{"error": "联系方式不存在"})
		return
	}
	if err != nil {
		write(w, 500, map[string]string{"error": "保存失败"})
		return
	}
	write(w, 200, map[string]string{"status": "updated"})
}
func (h handler) image(w http.ResponseWriter, r *http.Request) {
	id, err := contactID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	var data []byte
	var mime string
	var updatedAt int64
	err = h.db.QueryRow(`SELECT image_data,image_mime,updated_at FROM support_contacts WHERE id=? AND visible=1 AND image_data IS NOT NULL`, id).Scan(&data, &mime, &updatedAt)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	etag := `"` + strconv.FormatInt(id, 10) + `-` + strconv.FormatInt(updatedAt, 10) + `"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	_, _ = w.Write(data)
}
func (h handler) putImage(w http.ResponseWriter, r *http.Request) {
	id, err := contactID(r)
	if err != nil {
		write(w, 400, map[string]string{"error": "联系方式不存在"})
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxImageBytes+1))
	if err != nil || len(data) == 0 || len(data) > maxImageBytes {
		write(w, 400, map[string]string{"error": "图片必须小于2MB"})
		return
	}
	mime := http.DetectContentType(data)
	if mime != "image/jpeg" && mime != "image/png" {
		write(w, 400, map[string]string{"error": "仅支持JPG或PNG图片"})
		return
	}
	if _, _, err = image.DecodeConfig(bytes.NewReader(data)); err != nil {
		write(w, 400, map[string]string{"error": "图片文件无效"})
		return
	}
	admin, _ := h.admin(r)
	res, err := h.db.Exec(`UPDATE support_contacts SET image_data=?,image_mime=?,updated_by=?,updated_at=? WHERE id=?`, data, mime, admin, time.Now().UTC().UnixMilli(), id)
	if err != nil {
		write(w, 500, map[string]string{"error": "图片保存失败"})
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		write(w, 404, map[string]string{"error": "联系方式不存在"})
		return
	}
	write(w, 200, map[string]string{"status": "updated"})
}
func (h handler) deleteImage(w http.ResponseWriter, r *http.Request) {
	id, err := contactID(r)
	if err != nil {
		write(w, 400, map[string]string{"error": "联系方式不存在"})
		return
	}
	admin, _ := h.admin(r)
	res, err := h.db.Exec(`UPDATE support_contacts SET image_data=NULL,image_mime='',updated_by=?,updated_at=? WHERE id=?`, admin, time.Now().UTC().UnixMilli(), id)
	if err != nil {
		write(w, 500, map[string]string{"error": "图片删除失败"})
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		write(w, 404, map[string]string{"error": "联系方式不存在"})
		return
	}
	w.WriteHeader(204)
}
func (h handler) move(w http.ResponseWriter, r *http.Request) {
	id, err := contactID(r)
	if err != nil {
		write(w, 400, map[string]string{"error": "移动参数无效"})
		return
	}
	var in struct {
		Direction string `json:"direction"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Direction != "up" && in.Direction != "down" {
		write(w, 400, map[string]string{"error": "移动参数无效"})
		return
	}
	tx, err := h.db.Begin()
	if err != nil {
		write(w, 500, map[string]string{"error": "移动失败"})
		return
	}
	defer tx.Rollback()
	var order int
	if err = tx.QueryRow(`SELECT sort_order FROM support_contacts WHERE id=?`, id).Scan(&order); err != nil {
		write(w, 404, map[string]string{"error": "联系方式不存在"})
		return
	}
	op, sort := "<", "DESC"
	if in.Direction == "down" {
		op, sort = ">", "ASC"
	}
	var other, otherOrder int64
	err = tx.QueryRow(`SELECT id,sort_order FROM support_contacts WHERE sort_order `+op+` ? ORDER BY sort_order `+sort+`,id `+sort+` LIMIT 1`, order).Scan(&other, &otherOrder)
	if errors.Is(err, sql.ErrNoRows) {
		write(w, 200, map[string]string{"status": "unchanged"})
		return
	}
	if err != nil {
		write(w, 500, map[string]string{"error": "移动失败"})
		return
	}
	_, err = tx.Exec(`UPDATE support_contacts SET sort_order=CASE id WHEN ? THEN ? WHEN ? THEN ? END WHERE id IN (?,?)`, id, otherOrder, other, order, id, other)
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		write(w, 500, map[string]string{"error": "移动失败"})
		return
	}
	write(w, 200, map[string]string{"status": "moved"})
}
