package web

import (
	"net/http"
	"strconv"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

func managementQuery(r *http.Request, kind string) (shop.ManagementQuery, error) {
	v := r.URL.Query()
	q := shop.ManagementQuery{Page: 1, Limit: 25, Q: v.Get("q"), Status: v.Get("status"), Payment: v.Get("payment")}
	for name, target := range map[string]*int{"page": &q.Page, "limit": &q.Limit} {
		if raw := v.Get(name); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 1 {
				return q, shop.ErrInvalid
			}
			*target = n
		}
	}
	return q.Normalized(kind)
}

func (s *Server) managementPageRoutes(m *http.ServeMux) {
	orderDetails := s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		order, err := s.App.ManagementOrder(r.Context(), u, r.PathValue("id"))
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, order)
	}, true)
	m.HandleFunc("GET /api/seller/orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		orderDetails(w, r)
	})
	register := func(pattern, kind string, fn func(http.ResponseWriter, *http.Request, shop.User, shop.ManagementQuery)) {
		h := s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
			q, err := managementQuery(r, kind)
			if err != nil {
				failure(w, err)
				return
			}
			fn(w, r, u, q)
		}, true)
		m.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "private, no-store")
			h(w, r)
		})
	}
	register("GET /api/seller/products/page", "products", func(w http.ResponseWriter, r *http.Request, u shop.User, q shop.ManagementQuery) {
		out, err := s.App.ManagementProductsPage(r.Context(), u, q)
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, out)
	})
	register("GET /api/seller/orders/page", "orders", func(w http.ResponseWriter, r *http.Request, u shop.User, q shop.ManagementQuery) {
		out, err := s.App.ManagementOrdersPage(r.Context(), u, q)
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, out)
	})
}
