package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/PouryDev/storefront/internal/usecase/commerce"
	"github.com/PouryDev/storefront/internal/usecase/identity"
)

func TestProductDecodePreservesExplicitNullAndRejectsUnknownFields(t *testing.T) {
	for _, c := range []struct {
		body              string
		explicit, invalid bool
	}{
		{body: `{"name":"Legacy","brand":"Legacy Brand"}`},
		{body: `{"name":"Unbranded","brand":"Stale label","brandId":null}`, explicit: true},
		{body: `{"name":"Unknown","surprise":true}`, invalid: true},
		{body: `{"name":"Unknown nested","variants":[{"surprise":true}]}`, invalid: true},
		{body: `{"brandId":42}`, invalid: true},
	} {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/seller/products", strings.NewReader(c.body))
		p, err := decodeProduct(httptest.NewRecorder(), r)
		if (err != nil) != c.invalid || err == nil && p.BrandIDExplicit != c.explicit {
			t.Fatalf("decode %s: %+v %v", c.body, p, err)
		}
	}
}

type taxonomyWebFixture struct{ *serviceFixture }

func (*taxonomyWebFixture) Categories(context.Context) ([]shop.Category, error) {
	return []shop.Category{{ID: "cat", Name: "دسته", Revision: 1}}, nil
}
func (*taxonomyWebFixture) Brands(context.Context) ([]shop.Brand, error) {
	return []shop.Brand{{ID: "brand", Name: "برند", Revision: 1}}, nil
}
func (*taxonomyWebFixture) SaveCategory(_ context.Context, c shop.Category) (shop.Category, error) {
	c.Revision++
	return c, nil
}
func (*taxonomyWebFixture) SaveBrand(_ context.Context, b shop.Brand) (shop.Brand, error) {
	b.Revision++
	return b, nil
}
func (*taxonomyWebFixture) DeleteCategory(context.Context, string, int) error { return nil }
func (*taxonomyWebFixture) DeleteBrand(context.Context, string, int) error    { return nil }
func (*taxonomyWebFixture) CatalogTaxonomy(context.Context) (shop.Taxonomy, int64, error) {
	return shop.Taxonomy{Categories: []shop.Category{}, Brands: []shop.Brand{}, Revision: 1}, 1, nil
}

func TestTaxonomyManagementRequiresSellerAndCSRF(t *testing.T) {
	r := &taxonomyWebFixture{serviceFixture: &serviceFixture{}}
	s := New(Server{Origin: fixtureOrigin, App: commerce.New(r, nil, fixtureOrigin), Auth: &identity.Service{Repo: sessionFixture{}}})
	m := http.NewServeMux()
	s.taxonomyRoutes(m)
	for _, path := range []string{"/api/seller/categories", "/api/seller/brands"} {
		for session, want := range map[string]int{"": http.StatusUnauthorized, "b": http.StatusForbidden, "a": http.StatusOK} {
			if w := request(t, m, http.MethodGet, path, session); w.Code != want {
				t.Fatalf("GET %s role %s: %d", path, session, w.Code)
			}
		}
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, strings.NewReader(`{"name":"نام","slug":"name","active":true}`))
		req.AddCookie(&http.Cookie{Name: "shop_session", Value: strings.Repeat("a", 64)})
		w := httptest.NewRecorder()
		m.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatal("taxonomy save bypassed CSRF")
		}
		req = httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, strings.NewReader(`{"name":"نام","slug":"name","active":true}`))
		req.AddCookie(&http.Cookie{Name: "shop_session", Value: strings.Repeat("a", 64)})
		req.Header.Set("X-CSRF-Token", "test-csrf")
		w = httptest.NewRecorder()
		m.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("valid taxonomy save: %d %s", w.Code, w.Body.String())
		}
	}
}
