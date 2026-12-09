package web

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

func (s *Server) catalogRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/catalog", s.catalogPage)
	m.HandleFunc("GET /api/products", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("ids") {
			ids := []string{}
			if raw := r.URL.Query().Get("ids"); raw != "" {
				ids = strings.Split(raw, ",")
			}
			products, err := s.App.ProductsByIDs(r.Context(), ids)
			if err != nil {
				failure(w, err)
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			jsonOut(w, http.StatusOK, products)
			return
		}
		if s.Catalog != nil {
			page, err := s.Catalog.Products(r.Context(), shop.CatalogQuery{Limit: 100})
			if err != nil {
				failure(w, err)
				return
			}
			jsonOut(w, http.StatusOK, page.Products)
			return
		}
		products, err := s.App.Products(r.Context())
		if err != nil {
			failure(w, err)
			return
		}
		public := make([]shop.Product, 0, len(products))
		for _, product := range products {
			if product.Active {
				public = append(public, product)
			}
		}
		jsonOut(w, http.StatusOK, public)
	})
	m.HandleFunc("GET /api/products/{slug}", s.catalogProduct)
	// Syndication and payment providers already receive these product URLs.
	m.HandleFunc("GET /products/{slug}", s.catalogProduct)
	m.HandleFunc("GET /api/seller/products", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		var products []shop.Product
		var err error
		if raw, ok := r.URL.Query()["ids"]; ok {
			if len(raw) != 1 || raw[0] == "" {
				failure(w, shop.ErrInvalid)
				return
			}
			products, err = s.App.ManagementProductSelection(r.Context(), u, strings.Split(raw[0], ","))
		} else {
			products, err = s.App.Products(r.Context())
		}
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, products)
	}, true))
}

func (s *Server) catalogProduct(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	product, err := s.App.ProductBySlug(r.Context(), slug)
	if errors.Is(err, shop.ErrNotFound) {
		if target, lookupErr := s.App.Redirect(r.Context(), "product", slug); lookupErr == nil && target != "" && target != slug {
			base := "/products/"
			if strings.HasPrefix(r.URL.Path, "/api/") {
				base = "/api/products/"
			}
			location := base + url.PathEscape(target)
			if r.URL.RawQuery != "" {
				location += "?" + r.URL.RawQuery
			}
			w.Header().Set("Location", location)
			w.WriteHeader(http.StatusMovedPermanently)
			return
		}
	}
	if err != nil {
		failure(w, err)
		return
	}
	if !product.Active {
		failure(w, shop.ErrNotFound)
		return
	}
	if !strings.HasPrefix(r.URL.Path, "/api/") {
		s.page(w, withSSRProduct(r, product))
		return
	}
	jsonOut(w, http.StatusOK, product)
}
