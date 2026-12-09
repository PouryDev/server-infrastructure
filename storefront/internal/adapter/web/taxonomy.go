package web

import (
	"encoding/json"
	"net/http"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

// decodeProduct keeps the HTTP boundary strict even though the domain accepts
// legacy JSON and distinguishes an omitted brandId from an explicit null.
func decodeProduct(w http.ResponseWriter, r *http.Request) (shop.Product, error) {
	type plain shop.Product
	var p shop.Product
	in := struct {
		*plain
		BrandID json.RawMessage `json:"brandId"`
	}{plain: (*plain)(&p)}
	if err := decode(w, r, &in); err != nil {
		return p, err
	}
	p.BrandIDExplicit = len(in.BrandID) > 0
	if p.BrandIDExplicit {
		if err := json.Unmarshal(in.BrandID, &p.BrandID); err != nil {
			return p, shop.ErrInvalid
		}
	}
	return p, nil
}

func (s *Server) taxonomyRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/catalog/taxonomy", func(w http.ResponseWriter, r *http.Request) {
		var out shop.Taxonomy
		var err error
		if s.Catalog != nil {
			out, err = s.Catalog.Taxonomy(r.Context())
		} else {
			out, err = s.App.CatalogTaxonomy(r.Context())
		}
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, out)
	})
	m.HandleFunc("GET /api/seller/categories", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		out, err := s.App.Categories(r.Context(), u)
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, out)
	}, true))
	m.HandleFunc("GET /api/seller/brands", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		out, err := s.App.Brands(r.Context(), u)
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, out)
	}, true))
	m.HandleFunc("POST /api/seller/categories", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		var in shop.Category
		if err := decode(w, r, &in); err != nil {
			failure(w, err)
			return
		}
		out, err := s.App.SaveCategory(r.Context(), u, in)
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, out)
	}, true))
	m.HandleFunc("POST /api/seller/brands", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		var in shop.Brand
		if err := decode(w, r, &in); err != nil {
			failure(w, err)
			return
		}
		out, err := s.App.SaveBrand(r.Context(), u, in)
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, out)
	}, true))
	for _, route := range []struct{ path, kind string }{{"categories", "category"}, {"brands", "brand"}} {
		m.HandleFunc("DELETE /api/seller/"+route.path+"/{id}", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
			var in struct {
				Revision int `json:"revision"`
			}
			if err := decode(w, r, &in); err != nil {
				failure(w, err)
				return
			}
			if err := s.App.DeleteTaxonomy(r.Context(), u, route.kind, r.PathValue("id"), in.Revision); err != nil {
				failure(w, err)
				return
			}
			jsonOut(w, http.StatusOK, map[string]bool{"ok": true})
		}, true))
	}
}
