package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

type projectedCatalogFixture struct {
	query shop.CatalogQuery
}

func (*projectedCatalogFixture) Taxonomy(context.Context) (shop.Taxonomy, error) {
	return shop.Taxonomy{Categories: []shop.Category{}, Brands: []shop.Brand{}}, nil
}

func (*projectedCatalogFixture) Config(context.Context) (shop.Settings, error) {
	return shop.Settings{Name: "Projected store", Modules: map[string]bool{"collections": true}, GapchiIdentitySecret: "hidden-secret"}, nil
}
func (*projectedCatalogFixture) Collections(context.Context) ([]shop.CollectionSummary, error) {
	return []shop.CollectionSummary{{Collection: shop.Collection{ID: "winter", Slug: "winter", Active: true}, Count: 501, Preview: []shop.ProductCard{{ID: "preview"}}}}, nil
}
func (f *projectedCatalogFixture) Collection(_ context.Context, slug string, q shop.CatalogQuery) (shop.CollectionPage, error) {
	f.query = q
	return shop.CollectionPage{Collection: shop.Collection{Slug: slug}, Products: []shop.ProductCard{{ID: "product-501"}}, Total: 501, NextCursor: "next", Revision: 42}, nil
}
func (f *projectedCatalogFixture) Products(_ context.Context, q shop.CatalogQuery) (shop.CatalogPage, error) {
	f.query = q
	return shop.CatalogPage{Products: []shop.ProductCard{{ID: "product-501"}}, Total: 501, Revision: 42}, nil
}
func (*projectedCatalogFixture) Facets(context.Context) (shop.CatalogFacets, error) {
	return shop.CatalogFacets{Tags: []string{"زمستان"}}, nil
}

func TestPublicCatalogUsesProjectionWithoutCommerceRepository(t *testing.T) {
	f := &projectedCatalogFixture{}
	s := New(Server{Catalog: f}) // Any commerce repository call would panic.
	m := http.NewServeMux()
	s.storefrontRoutes(m)
	s.catalogRoutes(m)
	for _, path := range []string{"/api/storefront", "/api/collections", "/api/collections/winter?limit=7&tag=warm&available=1", "/api/catalog?limit=7&discounted=1"} {
		w := request(t, m, http.MethodGet, path, "")
		if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "hidden-secret") {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		if strings.Contains(path, "?limit") && f.query.Limit != 7 {
			t.Fatal("pagination was not forwarded")
		}
	}
	w := request(t, m, http.MethodGet, "/api/collections/winter", "")
	var page struct {
		Collection shop.Collection `json:"collection"`
		Total      int             `json:"total"`
		Next       string          `json:"nextCursor"`
	}
	if json.Unmarshal(w.Body.Bytes(), &page) != nil || page.Collection.Slug != "winter" || page.Total != 501 || page.Next != "next" {
		t.Fatalf("collection envelope: %s", w.Body.String())
	}
}

func TestCatalogQueryRejectsUnboundedAndMalformedFilters(t *testing.T) {
	for _, query := range []string{"limit=0", "limit=101", "limit=x", "min=-1", "max=x", "min=20&max=10", "sort=arbitrary-sql", "cursor=" + strings.Repeat("x", 201)} {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/catalog?"+query, nil)
		if _, err := catalogQuery(r); err == nil {
			t.Errorf("accepted %s", query)
		}
	}
}
