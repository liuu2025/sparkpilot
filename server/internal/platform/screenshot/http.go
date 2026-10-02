package screenshot

import (
	"net/http"
)

type OwnerFunc func(*http.Request) (string, bool)

func (s Store) RegisterHTTP(mux *http.ServeMux, owner OwnerFunc, admin OwnerFunc) {
	mux.HandleFunc("GET /api/v1/error-screenshots/{id}", func(w http.ResponseWriter, r *http.Request) {
		ownerID, ok := owner(r)
		if !ok {
			http.Error(w, "请先登录平台账号", http.StatusUnauthorized)
			return
		}
		image, err := s.Open(ownerID, r.PathValue("id"))
		if err != nil && admin != nil {
			if _, isAdmin := admin(r); isAdmin {
				image, err = s.OpenAdmin(r.PathValue("id"))
			}
		}
		if err != nil {
			http.Error(w, "screenshot not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(image)
	})
}
