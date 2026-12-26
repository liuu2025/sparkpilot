package screenshot

import (
	"net/http"
	"strconv"
)

type OwnerFunc func(*http.Request) (string, bool)

func (s Store) RegisterHTTP(mux *http.ServeMux, owner OwnerFunc, admin OwnerFunc) {
	mux.HandleFunc("GET /api/v1/error-screenshots/{id}", func(w http.ResponseWriter, r *http.Request) {
		ownerID, ok := owner(r)
		if !ok {
			http.Error(w, "请先登录平台账号", http.StatusUnauthorized)
			return
		}
		id := r.PathValue("id")
		etag := `"` + id + `"`
		// Verify access even on conditional requests before returning 304.
		image, err := s.Open(ownerID, id)
		if err != nil && admin != nil {
			if _, isAdmin := admin(r); isAdmin {
				image, err = s.OpenAdmin(id)
			}
		}
		if err != nil {
			http.Error(w, "screenshot not found", http.StatusNotFound)
			return
		}
		// Screenshot IDs are immutable 32-hex random identifiers; allow private caching.
		w.Header().Set("ETag", etag)
		w.Header().Set("Cache-Control", "private, max-age=86400, immutable")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		contentType := "image/png"
		if len(image) >= 2 && image[0] == 0xff && image[1] == 0xd8 {
			contentType = "image/jpeg"
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Content-Length", strconv.Itoa(len(image)))
		_, _ = w.Write(image)
	})
}
