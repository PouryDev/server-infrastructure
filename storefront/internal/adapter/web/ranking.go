package web

import "net/http"

func (s *Server) rankingRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/catalog/ranking", func(w http.ResponseWriter, r *http.Request) {
		ids, err := s.App.CatalogRanking(r.Context())
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, ids)
	})
}
