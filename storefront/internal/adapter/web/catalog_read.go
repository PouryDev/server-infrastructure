package web

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

// PublicCatalog serves the disposable Redis read cache backed by the durable
// catalog projection. Transactional product/checkout reads remain in commerce.
type PublicCatalog interface {
	Config(context.Context) (shop.Settings, error)
	Collections(context.Context) ([]shop.CollectionSummary, error)
	Collection(context.Context, string, shop.CatalogQuery) (shop.CollectionPage, error)
	Products(context.Context, shop.CatalogQuery) (shop.CatalogPage, error)
	Facets(context.Context) (shop.CatalogFacets, error)
	Taxonomy(context.Context) (shop.Taxonomy, error)
}

func catalogQuery(r *http.Request) (shop.CatalogQuery, error) {
	v := r.URL.Query()
	q := shop.CatalogQuery{
		Search: strings.TrimSpace(v.Get("q")), Category: v.Get("category"), Brand: v.Get("brand"),
		Tag: v.Get("tag"), Size: v.Get("size"), Color: v.Get("color"), Sort: v.Get("sort"), Cursor: v.Get("cursor"),
		Available:  v.Get("available") == "1" || v.Get("available") == "true",
		Discounted: v.Get("discounted") == "1" || v.Get("discounted") == "true", Limit: 24,
	}
	for _, value := range []string{q.Search, q.Category, q.Brand, q.Tag, q.Size, q.Color} {
		if len(value) > 300 || strings.ContainsAny(value, "\x00\r\n") {
			return q, shop.ErrInvalid
		}
	}
	if len(q.Cursor) > 200 {
		return q, shop.ErrInvalid
	}
	if raw := v.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100 {
			return q, shop.ErrInvalid
		}
		q.Limit = n
	}
	for key, target := range map[string]*int64{"min": &q.Min, "max": &q.Max} {
		if raw := v.Get(key); raw != "" {
			n, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || n < 0 || n > 1_000_000_000_000_000 {
				return q, shop.ErrInvalid
			}
			*target = n
		}
	}
	if q.Max > 0 && q.Min > q.Max {
		return q, shop.ErrInvalid
	}
	switch q.Sort {
	case "", "newest", "price-asc", "price-desc", "popular", "discount":
	default:
		return q, shop.ErrInvalid
	}
	return q, nil
}

func (s *Server) catalogPage(w http.ResponseWriter, r *http.Request) {
	q, err := catalogQuery(r)
	if err != nil {
		failure(w, err)
		return
	}
	if s.Catalog == nil {
		failure(w, shop.ErrNotFound)
		return
	}
	page, err := s.Catalog.Products(r.Context(), q)
	if err != nil {
		failure(w, err)
		return
	}
	facets, err := s.Catalog.Facets(r.Context())
	if err != nil {
		failure(w, err)
		return
	}
	jsonOut(w, http.StatusOK, struct {
		shop.CatalogPage
		Facets shop.CatalogFacets `json:"facets"`
	}{page, facets})
}
