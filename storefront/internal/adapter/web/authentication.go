package web

import (
	"net/http"
	"strings"
)

func (s *Server) authenticationRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/auth/options", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		jsonOut(w, http.StatusOK, s.Auth.Options())
	})
	m.HandleFunc("POST /api/auth/register", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name     string `json:"name"`
			Phone    string `json:"phone"`
			Password string `json:"password"`
		}
		if err := decode(w, r, &in); err != nil {
			failure(w, err)
			return
		}
		u, token, csrf, err := s.Auth.Register(r.Context(), in.Name, in.Phone, in.Password, r.Header.Get("X-Real-IP"))
		if err != nil {
			failure(w, err)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "shop_session", Value: token, Path: "/", HttpOnly: true, Secure: strings.HasPrefix(s.Origin, "https:"), SameSite: http.SameSiteLaxMode, MaxAge: 86400})
		jsonOut(w, http.StatusCreated, map[string]any{"user": u, "csrf": csrf})
	})
}
