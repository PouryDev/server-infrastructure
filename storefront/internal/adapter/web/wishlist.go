package web

import (
	"net/http"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

func (s *Server) wishlistRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/account/wishlist", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		w.Header().Set("Cache-Control", "private, no-store")
		ids, err := s.App.Wishlist(r.Context(), u)
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, ids)
	}, false))
	m.HandleFunc("POST /api/account/wishlist", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		w.Header().Set("Cache-Control", "private, no-store")
		var in struct {
			ProductIDs *[]string `json:"productIds"`
		}
		if err := decode(w, r, &in); err != nil {
			failure(w, err)
			return
		}
		if in.ProductIDs == nil {
			failure(w, shop.ErrInvalid)
			return
		}
		ids, err := s.App.SaveWishlist(r.Context(), u, *in.ProductIDs)
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, ids)
	}, false))
}
