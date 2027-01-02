package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
)

func (h Handler) managementAccount(w http.ResponseWriter, r *http.Request) {
	admin, _ := h.Admin(r)
	result, err := h.Accounts.AdminAccount(admin, r.PathValue("uid"))
	if err != nil {
		failure(w, err)
		return
	}
	write(w, 200, result)
}
func (h Handler) managementSettings(w http.ResponseWriter, r *http.Request) {
	admin, _ := h.Admin(r)
	result, err := h.Accounts.AdminSettings(admin, r.PathValue("uid"))
	if err != nil {
		failure(w, err)
		return
	}
	write(w, 200, result)
}
func (h Handler) managementSave(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Message            string   `json:"message_text"`
		Include            bool     `json:"include_real_time"`
		MessageTimeFormat  string   `json:"message_time_format"`
		DefaultContentType string   `json:"default_content_type"`
		DefaultEmojiName   string   `json:"default_emoji_name"`
		Times              []string `json:"schedule_times"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || decoder.Decode(&struct{}{}) != io.EOF {
		write(w, 400, map[string]string{"error": "invalid request"})
		return
	}
	admin, _ := h.Admin(r)
	result, err := h.Accounts.AdminSaveSettings(admin, r.PathValue("uid"), input.Message, input.Include, input.MessageTimeFormat, input.DefaultContentType, input.DefaultEmojiName, input.Times)
	if err != nil {
		failure(w, err)
		return
	}
	write(w, 200, result)
}
func (h Handler) managementAutomatic(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Enabled *bool `json:"enabled"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || input.Enabled == nil || decoder.Decode(&struct{}{}) != io.EOF {
		write(w, 400, map[string]string{"error": "invalid request"})
		return
	}
	admin, _ := h.Admin(r)
	result, err := h.Accounts.AdminAutomatic(admin, r.PathValue("uid"), *input.Enabled)
	if err != nil {
		failure(w, err)
		return
	}
	write(w, 200, result)
}
