package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/PouryDev/storefront/internal/usecase/commerce"
	"github.com/PouryDev/storefront/internal/usecase/identity"
)

const fixtureOrigin = "http://shoptest.localhost"

type serviceFixture struct {
	commerce.Repository
	settings shop.Settings
	products []shop.Product
	order    shop.Order
}

func (f *serviceFixture) Settings(context.Context, bool) (shop.Settings, error) {
	return f.settings, nil
}

func (f *serviceFixture) Products(context.Context) ([]shop.Product, error) {
	return f.products, nil
}

func (f *serviceFixture) ProductBySlug(_ context.Context, slug string) (shop.Product, error) {
	for _, product := range f.products {
		if product.Slug == slug {
			return product, nil
		}
	}
	return shop.Product{}, shop.ErrNotFound
}

func (f *serviceFixture) Redirect(_ context.Context, kind, slug string) (string, error) {
	if kind == "product" && slug == "old" {
		return "cup", nil
	}
	return "", shop.ErrNotFound
}

func (f *serviceFixture) Order(_ context.Context, id string, _ bool) (shop.Order, error) {
	if id != f.order.ID || id == "" {
		return shop.Order{}, shop.ErrNotFound
	}
	return f.order, nil
}

func (f *serviceFixture) Atomic(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func (f *serviceFixture) SaveOrder(_ context.Context, order shop.Order) error {
	f.order = order
	return nil
}

func (f *serviceFixture) Audit(context.Context, string, string, string) error { return nil }

type sessionFixture struct {
	identity.Repository
}

func (sessionFixture) Session(_ context.Context, digest string) (shop.User, string, error) {
	if digest == identity.Hash(strings.Repeat("a", 64)) {
		return shop.User{ID: "owner", Role: "seller"}, "test-csrf", nil
	}
	if digest == identity.Hash(strings.Repeat("b", 64)) {
		return shop.User{ID: "buyer", Role: "customer"}, "test-csrf", nil
	}
	return shop.User{}, "", shop.ErrForbidden
}

func fixtureHandler(repo *serviceFixture, payments commerce.PaymentRegistry, demo bool) http.Handler {
	return New(Server{
		Origin: fixtureOrigin,
		App:    commerce.New(repo, payments, fixtureOrigin),
		Auth:   &identity.Service{Repo: sessionFixture{}},
		Demo:   demo,
	}).Handler()
}

func request(t *testing.T, handler http.Handler, method, path, session string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), method, fixtureOrigin+path, nil)
	if session != "" {
		r.AddCookie(&http.Cookie{Name: "shop_session", Value: strings.Repeat(session, 64)})
	}
	if method == http.MethodPost {
		r.Header.Set("Origin", fixtureOrigin)
		r.Header.Set("X-CSRF-Token", "test-csrf")
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w
}

func TestHostAndOriginBoundary(t *testing.T) {
	handler := New(Server{Origin: fixtureOrigin}).Handler()
	for _, test := range []struct {
		method, url, origin string
		want                int
	}{
		{http.MethodGet, "http://evil.localhost/healthz", "", http.StatusOK},
		{http.MethodGet, "http://evil.localhost/", "", http.StatusForbidden},
		{http.MethodPost, fixtureOrigin + "/api/auth/otp", "http://evil.localhost", http.StatusForbidden},
		{http.MethodPost, fixtureOrigin + "/api/auth/otp", "", http.StatusForbidden},
	} {
		r := httptest.NewRequestWithContext(t.Context(), test.method, test.url, nil)
		r.Header.Set("Origin", test.origin)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != test.want {
			t.Errorf("%s %s returned %d, want %d", test.method, test.url, w.Code, test.want)
		}
	}
}

func TestSingleTemplatePagesAndRetiredCMSRoutes(t *testing.T) {
	handler := New(Server{Origin: fixtureOrigin, Catalog: &projectedCatalogFixture{}, App: commerce.New(&serviceFixture{}, nil, fixtureOrigin), Auth: &identity.Service{Repo: sessionFixture{}}, Demo: true}).Handler()
	for _, path := range []string{"/", "/shop", "/search?q=shirt", "/cart", "/order", "/checkout", "/seller", "/admin", "/account", "/collections/autumn", "/flashsales", "/outlet", "/brands", "/pages/shopping-guide", "/blog"} {
		w := request(t, handler, http.MethodGet, path, "")
		if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
			t.Errorf("store page %s returned %d %v", path, w.Code, w.Header())
		}
		if !strings.Contains(w.Body.String(), "Projected store") || !strings.Contains(w.Body.String(), `/assets/storefront-bundle.js`) {
			t.Errorf("store page %s did not contain the branded application shell", path)
		}
	}
	// The single fixed storefront does not restore the retired publishing APIs,
	// theme picker, fragment renderer or offline service worker.
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/api/seller/articles"}, {http.MethodPost, "/api/seller/articles"},
		{http.MethodGet, "/api/seller/pages"}, {http.MethodPost, "/api/seller/pages"},
		{http.MethodGet, "/api/seller/themes"}, {http.MethodGet, "/fragments/rail"},
		{http.MethodGet, "/sw.js"}, {http.MethodGet, "/manifest.webmanifest"},
		{http.MethodGet, "/assets/style.css"}, {http.MethodGet, "/nonexistent-route"},
	} {
		w := request(t, handler, route.method, route.path, "a")
		if w.Code != http.StatusNotFound {
			t.Errorf("%s %s returned %d, want 404", route.method, route.path, w.Code)
		}
	}
}

func TestResponsiveStorefrontShellAndAssets(t *testing.T) {
	runtimeLinks := regexp.MustCompile(`(?:src|href)="(/assets/[^"?]+\.(?:js|css)(?:\?[^"]*)?)"`)
	var releaseVersion string
	handler := fixtureHandler(&serviceFixture{settings: shop.Settings{Name: `<script>alert("brand")</script>`}}, nil, false)
	for _, path := range []string{"/", "/order", "/seller", "/admin"} {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, fixtureOrigin+path, nil)
		r.Header.Set("Accept", "text/html")
		r.Header.Set("User-Agent", "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) Mobile")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		body := w.Body.String()
		for _, required := range []string{`lang="fa"`, `dir="rtl"`, `name="viewport"`, `width=device-width`, `<main id="app"`, `src="/assets/storefront-bundle.js?v=`} {
			if !strings.Contains(body, required) {
				t.Errorf("mobile shell %s is missing %s", path, required)
			}
		}
		links := runtimeLinks.FindAllStringSubmatch(body, -1)
		if len(links) != 2 {
			t.Fatalf("%s must load one stylesheet and one script; got %d", path, len(links))
		}
		for _, link := range links {
			assetURL, err := url.Parse(link[1])
			if err != nil || assetURL.Query().Get("v") == "" {
				t.Fatalf("%s has an unversioned runtime asset %s", path, link[1])
			}
			version := assetURL.Query().Get("v")
			if releaseVersion == "" {
				releaseVersion = version
			}
			if version != releaseVersion {
				t.Errorf("%s mixed runtime releases: %s and %s", path, releaseVersion, version)
			}
			assetResponse := request(t, handler, http.MethodGet, link[1], "")
			if assetResponse.Code != http.StatusOK || assetResponse.Body.Len() == 0 {
				t.Errorf("%s runtime asset %s returned %d", path, link[1], assetResponse.Code)
			}
			if !strings.Contains(assetResponse.Header().Get("Cache-Control"), "immutable") {
				t.Fatal("versioned bundle must use the browser cache")
			}
		}
		if strings.Contains(body, `<script>alert("brand")</script>`) || !strings.Contains(body, "&lt;script&gt;") {
			t.Errorf("%s did not escape the configured store name", path)
		}
		csp := w.Header().Get("Content-Security-Policy")
		if !strings.Contains(csp, "script-src 'self'") || strings.Contains(csp, "script-src 'self' 'unsafe-inline'") {
			t.Errorf("%s has an unsafe script policy: %s", path, csp)
		}
	}
	for _, asset := range []struct{ path, kind string }{
		{"/assets/storefront.js", "javascript"}, {"/assets/panel.js", "javascript"},
		{"/assets/storefront.css", "text/css"}, {"/assets/panel.css", "text/css"},
		{"/assets/images/hero-1.jpg", "image/jpeg"}, {"/assets/images/category-1.png", "image/png"},
		{"/assets/images/yekanbakh-regular.woff2", "font/woff2"}, {"/assets/favicon.svg", "image/svg+xml"},
	} {
		w := request(t, handler, http.MethodGet, asset.path, "")
		if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Content-Type"), asset.kind) || w.Body.Len() == 0 {
			t.Errorf("asset %s returned %d %v (%d bytes)", asset.path, w.Code, w.Header(), w.Body.Len())
		}
		if !strings.Contains(w.Header().Get("Cache-Control"), "max-age=") {
			t.Errorf("asset %s was not cacheable", asset.path)
		}
	}
	for _, path := range []string{"/account", "/checkout", "/seller", "/admin"} {
		w := request(t, handler, http.MethodGet, path, "")
		if w.Header().Get("Cache-Control") != "private, no-store" {
			t.Errorf("private shell %s can be cached: %s", path, w.Header().Get("Cache-Control"))
		}
	}
}

func TestCatalogAPIAndProductBrowserRepresentation(t *testing.T) {
	handler := fixtureHandler(&serviceFixture{products: []shop.Product{
		{ID: "active", Slug: "cup", Active: true, Image: "/assets/mug.jpg"},
		{ID: "draft", Slug: "draft"},
	}}, nil, false)

	w := request(t, handler, http.MethodGet, "/api/products", "")
	var products []map[string]any
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &products) != nil || len(products) != 1 || products[0]["id"] != "active" {
		t.Fatalf("catalog response %d: %s", w.Code, w.Body.String())
	}
	for _, key := range []string{"attachments", "variants"} {
		if _, ok := products[0][key].([]any); !ok {
			t.Fatalf("%s must be an array", key)
		}
	}
	for _, path := range []string{"/api/products/cup", "/products/cup?variant=v"} {
		w = request(t, handler, http.MethodGet, path, "")
		kind := "application/json"
		if strings.HasPrefix(path, "/products/") {
			kind = "text/html"
		}
		if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), kind) {
			t.Errorf("%s returned %d %v", path, w.Code, w.Header())
		}
	}
	// Feed clients retain JSON while a browser receives the product experience.
	for _, path := range []string{"/api/products/cup", "/products/cup?variant=v", "/products/draft"} {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, fixtureOrigin+path, nil)
		r.Header.Set("Accept", "text/html,application/xhtml+xml")
		w = httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if path == "/products/draft" {
			if w.Code != http.StatusNotFound {
				t.Errorf("draft browser product returned %d", w.Code)
			}
			continue
		}
		kind := "text/html"
		if strings.HasPrefix(path, "/api/") {
			kind = "application/json"
		}
		if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), kind) {
			t.Errorf("browser request %s returned %d %v", path, w.Code, w.Header())
		}
	}
	w = request(t, handler, http.MethodGet, "/products/old?variant=v", "")
	if w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != "/products/cup?variant=v" {
		t.Errorf("legacy URL returned %d %v", w.Code, w.Header())
	}
	w = request(t, handler, http.MethodGet, "/assets/mug.jpg", "")
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/jpeg" {
		t.Errorf("product image returned %d %v", w.Code, w.Header())
	}
	w = request(t, handler, http.MethodGet, "/api/products/draft", "")
	if w.Code != http.StatusNotFound {
		t.Errorf("nonpublic product returned %d", w.Code)
	}
}

func TestSellerSettingsReadRequiresRoleAndRedactsSecrets(t *testing.T) {
	handler := fixtureHandler(&serviceFixture{settings: shop.Settings{
		Name: "Shop", Gateways: []shop.Gateway{{ID: "zibal", Credential: "gateway-secret"}},
		Torob: shop.TorobSettings{WebhookToken: "torob-secret"},
	}}, nil, false)
	for session, want := range map[string]int{"": http.StatusUnauthorized, "b": http.StatusForbidden, "a": http.StatusOK} {
		w := request(t, handler, http.MethodGet, "/api/seller/settings", session)
		if w.Code != want || strings.Contains(w.Body.String(), "gateway-secret") || strings.Contains(w.Body.String(), "torob-secret") {
			t.Errorf("unexpected seller settings response %d: %s", w.Code, w.Body.String())
		}
	}
}

func TestDemoPaymentAndOrderReadReturnAPIResponses(t *testing.T) {
	handler := fixtureHandler(&serviceFixture{order: shop.Order{
		ID: "test", UserID: "buyer", Gateway: "demo", Status: "processing", PaymentStatus: "paid",
	}}, nil, true)
	w := request(t, handler, http.MethodGet, "/payment/demo/test", "b")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"confirmationPath":"/api/payment/demo/test"`) {
		t.Fatalf("demo read %d: %s", w.Code, w.Body.String())
	}
	w = request(t, handler, http.MethodPost, "/api/payment/demo/test", "b")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"redirect":"/api/orders/test"`) {
		t.Fatalf("demo confirmation %d: %s", w.Code, w.Body.String())
	}
	for session, want := range map[string]int{"": http.StatusUnauthorized, "a": http.StatusNotFound, "b": http.StatusOK} {
		w = request(t, handler, http.MethodGet, "/api/orders/test", session)
		if w.Code != want {
			t.Errorf("order returned %d, want %d", w.Code, want)
		}
	}
}

type providerFixture struct {
	commerce.PaymentProvider
}

func (providerFixture) Provider(id string) (commerce.PaymentProvider, bool) {
	if id != "tara" {
		return nil, false
	}
	return providerFixture{}, true
}

func (providerFixture) Callback(_ shop.Order, values map[string]string) (map[string]string, error) {
	if values["status"] != "success" {
		return nil, shop.ErrInvalid
	}
	return map[string]string{"status": values["status"]}, nil
}

func (providerFixture) Verify(context.Context, shop.Gateway, shop.Order) (string, error) {
	return "verified-reference", nil
}

func (providerFixture) Redirect(_ shop.Gateway, authority string) (string, map[string]string, error) {
	return "https://pay.tara360.ir/pay/api/ipgPurchase", map[string]string{"username": `a"<b`, "token": authority}, nil
}

func TestProviderHandoffAndCallbackWithoutStorePages(t *testing.T) {
	repo := &serviceFixture{order: shop.Order{
		ID: "payment", UserID: "buyer", Gateway: "tara", Authority: "test-token", Status: "awaiting_payment", PaymentStatus: "pending",
	}}
	handler := fixtureHandler(repo, providerFixture{}, false)
	w := request(t, handler, http.MethodGet, "/payment/redirect/payment", "b")
	document := w.Body.String()
	if w.Code != http.StatusOK || !strings.Contains(document, `action="https://pay.tara360.ir/pay/api/ipgPurchase"`) ||
		!strings.Contains(document, `name="token" value="test-token"`) || !strings.Contains(document, `a&#34;&lt;b`) ||
		strings.Contains(document, "/assets/") || strings.Contains(document, "/account") {
		t.Fatalf("unexpected Tara handoff %d: %s", w.Code, document)
	}

	for _, test := range []struct {
		form string
		code int
		want string
	}{
		{"Authority=wrong&status=success", http.StatusBadRequest, "invalid_binding"},
		{"Authority=test-token&status=canceled", http.StatusUnprocessableEntity, "unverified"},
		{"Authority=test-token&status=success", http.StatusOK, "verified"},
	} {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, fixtureOrigin+"/payment/callback/payment", strings.NewReader(test.form))
		r.Header.Set("Origin", "https://pay.tara360.ir")
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		var response map[string]string
		if w.Code != test.code || w.Header().Get("Location") != "" || json.Unmarshal(w.Body.Bytes(), &response) != nil || response["status"] != test.want {
			t.Errorf("callback returned %d %v: %s", w.Code, w.Header(), w.Body.String())
		}
	}
	if repo.order.PaymentStatus != "paid" || repo.order.Reference != "verified-reference" {
		t.Fatalf("provider callback did not persist verification: %+v", repo.order)
	}
}

func TestProviderLogosAreBundledAndServedAsImages(t *testing.T) {
	handler := New(Server{Origin: fixtureOrigin, Catalog: &projectedCatalogFixture{}, App: commerce.New(&serviceFixture{}, nil, fixtureOrigin), Auth: &identity.Service{Repo: sessionFixture{}}}).Handler()
	for _, file := range []string{"zibal.svg", "zarinpal.png", "snappay.svg", "digipay.svg", "azkivam.svg", "torobpay.png", "tara.svg"} {
		w := request(t, handler, http.MethodGet, "/assets/payments/"+file, "")
		if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), "image/") || w.Body.Len() < 100 {
			t.Fatalf("provider logo %s: status=%d type=%s", file, w.Code, w.Header().Get("Content-Type"))
		}
	}
	if w := request(t, handler, http.MethodGet, "/assets/payments/missing.svg", ""); w.Code != http.StatusNotFound {
		t.Fatal("missing logo should not return a product image")
	}
}
