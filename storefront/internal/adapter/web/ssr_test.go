package web

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

type ssrCatalogFixture struct {
	projectedCatalogFixture
	calls int
}

func (f *ssrCatalogFixture) Products(ctx context.Context, q shop.CatalogQuery) (shop.CatalogPage, error) {
	f.calls++
	f.query = q
	return shop.CatalogPage{Products: []shop.ProductCard{{ID: "one", Slug: "one", Name: `محصول <script>alert(1)</script>`, Image: "/assets/test.jpg", Active: true, Variants: []shop.Variant{{Price: 120000, Stock: 2}}}}, Total: 2, NextCursor: "page-two"}, nil
}
func (f *ssrCatalogFixture) Taxonomy(context.Context) (shop.Taxonomy, error) {
	return shop.Taxonomy{Categories: []shop.Category{{ID: "men", Name: "مردانه", Slug: "men", Image: "/assets/men.jpg", Active: true}}, Brands: []shop.Brand{{ID: "brand", Name: "برند نمونه", Slug: "brand", Logo: "/assets/brand.jpg", Active: true}}}, nil
}
func TestPublicSSRUsesBoundedProjectionAndEscapesHTMLAndBootstrap(t *testing.T) {
	catalog := &ssrCatalogFixture{}
	server := &Server{Catalog: catalog}
	settings := shop.Settings{Name: `فروشگاه </script><script>alert(2)</script>`, GapchiIdentitySecret: "private-secret", Gateways: []shop.Gateway{{ID: "zibal", Credential: "private-merchant", Enabled: true}}, Modules: map[string]bool{}}
	request := httptest.NewRequestWithContext(t.Context(), "GET", "http://shop.localhost/shop?sort=cheap&stock=1&min=125&max=500&limit=100", nil)
	html, raw := server.publicSSR(request, settings)
	if catalog.calls != 1 || catalog.query.Limit != 24 || catalog.query.Sort != "price-asc" || catalog.query.Min != 1250 || catalog.query.Max != 5000 || !catalog.query.Available {
		t.Fatal(catalog.calls, catalog.query)
	}
	if strings.Contains(string(html), "<script>") || !strings.Contains(string(html), "&lt;script&gt;") {
		t.Fatal(string(html))
	}
	if strings.Contains(string(raw), "</script>") || strings.Contains(string(raw), "private-secret") || strings.Contains(string(raw), "private-merchant") {
		t.Fatal(string(raw))
	}
	var boot struct {
		Config  ssrConfig `json:"config"`
		Catalog struct {
			shop.CatalogPage
			Facets shop.CatalogFacets `json:"facets"`
		} `json:"catalog"`
	}
	if err := json.Unmarshal([]byte(raw), &boot); err != nil || len(boot.Catalog.Products) != 1 || boot.Config.Taxonomy.Categories[0].Name != "مردانه" {
		t.Fatal(boot, err)
	}
	if !strings.Contains(string(html), "page-two") || !strings.Contains(string(html), "۱۲٬۰۰۰") {
		t.Fatal(string(html))
	}
}
func TestProductSSRReusesLiveProductContextWithoutAnotherRepositoryRead(t *testing.T) {
	server := &Server{}
	product := shop.Product{ID: "one", Slug: "one", Name: "محصول زنده", Image: "/assets/product.jpg", Active: true, Variants: []shop.Variant{{Price: 100000, Stock: 2}}}
	request := withSSRProduct(httptest.NewRequestWithContext(t.Context(), "GET", "http://shop.localhost/products/one", nil), product)
	html, raw := server.publicSSR(request, shop.Settings{Name: "فروشگاه"})
	if !strings.Contains(string(html), "محصول زنده") || !strings.Contains(string(raw), `"product"`) {
		t.Fatal(string(html), string(raw))
	}
	product.Active = false
	request = withSSRProduct(request, product)
	html, raw = server.publicSSR(request, shop.Settings{})
	if strings.Contains(string(html), "محصول زنده") || strings.Contains(string(raw), `"product"`) {
		t.Fatal("inactive product exposed")
	}
}
func TestPublicSSRDirectoryArtworkHomeAndProtectedSkeleton(t *testing.T) {
	server := &Server{Catalog: &ssrCatalogFixture{}}
	for _, path := range []string{"/brands", "/categories"} {
		html, _ := server.publicSSR(httptest.NewRequestWithContext(t.Context(), "GET", "http://shop.localhost"+path, nil), shop.Settings{Name: "فروشگاه"})
		if !strings.Contains(string(html), "/assets/") || !strings.Contains(string(html), "<img") {
			t.Fatal(path, string(html))
		}
	}
	html, _ := server.publicSSR(httptest.NewRequestWithContext(t.Context(), "GET", "http://shop.localhost/", nil), shop.Settings{Name: "فروشگاه", Banners: []shop.PromoBanner{{ID: "hero", Image: "/assets/banner.jpg", MobileImage: "/assets/mobile.jpg", Alt: "پیشنهاد", Href: "/shop", Active: true}}})
	if !strings.Contains(string(html), "<picture>") || !strings.Contains(string(html), "/assets/mobile.jpg") {
		t.Fatal(string(html))
	}
	html, raw := server.publicSSR(httptest.NewRequestWithContext(t.Context(), "GET", "http://shop.localhost/seller/analytics", nil), shop.Settings{Name: "فروشگاه"})
	if !strings.Contains(string(html), `aria-busy="true"`) || !strings.Contains(string(html), "فضای کار فروشگاه") || strings.Contains(string(raw), "csrf") {
		t.Fatal(string(html), string(raw))
	}
}

type jemehCatalogFixture struct{ ssrCatalogFixture }

func (f *jemehCatalogFixture) Config(context.Context) (shop.Settings, error) {
	return shop.Settings{Name: "جمه", Theme: shop.Theme{Template: "jemeh-shop", Mode: "dark", Primary: "#bf224a", Accent: "#fb7185"}, Modules: map[string]bool{}, Banners: []shop.PromoBanner{{ID: "jemeh", Image: "/assets/jemeh.jpg", Alt: "انتخاب جمه", Href: "/shop", Active: true}}}, nil
}
func TestJemehInitialRenderingHasItsOwnHomeAndDoesNotSkinPanels(t *testing.T) {
	server := &Server{Catalog: &jemehCatalogFixture{}, Origin: "http://jemehshop.localhost"}
	for _, path := range []string{"/", "/seller", "/admin"} {
		recorder := httptest.NewRecorder()
		server.page(recorder, httptest.NewRequestWithContext(t.Context(), "GET", "http://jemehshop.localhost"+path, nil))
		body := recorder.Body.String()
		if path == "/" {
			if !strings.Contains(body, `<meta name="theme-color" content="#bf224a">`) || !strings.Contains(body, `data-storefront-template="jemeh-shop"`) || strings.Contains(body, "خودت باش.") || strings.Contains(body, "jemeh-intro") || !strings.Contains(body, "jemeh-hero-wrap") || strings.Contains(body, `class="winner"`) {
				t.Fatal("independent Jemeh home missing")
			}
		} else if !strings.Contains(body, `data-storefront-template=""`) || !strings.Contains(body, `data-theme="light"`) || strings.Contains(body, "jemeh-intro") {
			t.Fatal("public template applied to panel", path)
		}
	}
}
