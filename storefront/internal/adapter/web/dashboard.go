package web

import (
	"net/http"
	"strconv"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

func (s *Server) dashboardRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/seller/dashboard", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		days := 30
		if raw := r.URL.Query().Get("days"); raw != "" {
			var err error
			days, err = strconv.Atoi(raw)
			if err != nil {
				failure(w, shop.ErrInvalid)
				return
			}
		}
		out, err := s.App.Dashboard(r.Context(), u, days)
		if err != nil {
			failure(w, err)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		jsonOut(w, http.StatusOK, out)
	}, true))
}
