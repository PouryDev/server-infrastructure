package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	contract "github.com/PouryDev/storefront/internal/domain/commercecontract"
	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/PouryDev/storefront/internal/usecase/commerce"
)

type assistantHTTPFixture struct{ serviceFixture }

func (f *assistantHTTPFixture) Product(_ context.Context, id string) (shop.Product, error) {
	for _, p := range f.products {
		if p.ID == id {
			return p, nil
		}
	}
	return shop.Product{}, shop.ErrNotFound
}
func (f *assistantHTTPFixture) AssistantCatalogPage(context.Context, string, int) ([]shop.Product, string, error) {
	return f.products, "", nil
}

func assistantHTTP(t *testing.T) (*Server, *assistantHTTPFixture, http.Handler) {
	t.Helper()
	fixture := &assistantHTTPFixture{serviceFixture: serviceFixture{settings: shop.Settings{Name: "Store"}, products: []shop.Product{{ID: "p", Slug: "cup", Name: "فنجان", Active: true, Image: "/media/cup", Variants: []shop.Variant{{ID: "v", Name: "سفید", Price: 120000, Stock: 2}}}}}}
	s := New(Server{Origin: fixtureOrigin, GapchiCommerceToken: strings.Repeat("secret", 8), App: commerce.New(fixture, nil, fixtureOrigin)})
	return s, fixture, s.Handler()
}

func connectorRequest(handler http.Handler, method, path, body, token string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://store-service:8080"+path, strings.NewReader(body))
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w
}

func TestAssistantConnectorAuthenticationAndGuestCheckoutHandoff(t *testing.T) {
	s, fixture, handler := assistantHTTP(t)
	w := connectorRequest(handler, "GET", assistantCommercePath+"manifest", "", "")
	if w.Code != 403 {
		t.Fatalf("unauth internal host: %d", w.Code)
	}
	w = connectorRequest(handler, "GET", assistantCommercePath+"manifest", "", s.GapchiCommerceToken)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"version":"1"`) {
		t.Fatalf("manifest: %d %s", w.Code, w.Body.String())
	}
	body := `{"customer_ref":"opaque-guest","lines":[{"product_id":"p","variant_id":"v","quantity":2}],"idempotency_key":"checkout-1"}`
	w = connectorRequest(handler, "POST", assistantCommercePath+"checkout", body, s.GapchiCommerceToken)
	if w.Code != 200 {
		t.Fatalf("checkout: %d %s", w.Code, w.Body.String())
	}
	var checkout contract.Checkout
	if err := json.Unmarshal(w.Body.Bytes(), &checkout); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(checkout.URL)
	if err != nil || u.Scheme+"://"+u.Host != fixtureOrigin || u.Path != "/checkout" || u.RawQuery != "" || checkout.Quote.Total != 240000 {
		t.Fatalf("unsafe checkout: %+v %v", checkout, err)
	}
	fragment, _ := url.ParseQuery(u.Fragment)
	token := fragment.Get("gapchi_cart")
	if token == "" {
		t.Fatal("missing cart handoff")
	}
	redeem := func(token, origin string) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(map[string]string{"token": token})
		r := httptest.NewRequest("POST", fixtureOrigin+"/api/support/cart", strings.NewReader(string(raw)))
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	w = redeem(token, fixtureOrigin)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"productId":"p"`) {
		t.Fatalf("guest handoff: %d %s", w.Code, w.Body.String())
	}
	if fixture.order.ID != "" || fixture.products[0].Variants[0].Stock != 2 {
		t.Fatal("handoff created order or reserved stock")
	}
	if w = redeem(token, "https://evil.example"); w.Code != 403 {
		t.Fatal("cross-origin redemption accepted", w.Code)
	}
	if w = redeem(token+"tampered", fixtureOrigin); w.Code != 403 {
		t.Fatal("tampered cart accepted", w.Code)
	}
	fixture.products[0].Variants[0].Stock = 0
	if w = redeem(token, fixtureOrigin); w.Code != 409 {
		t.Fatalf("stale stock handoff accepted: %d %s", w.Code, w.Body.String())
	}
}

func TestAssistantHandoffExpiryAndCredentialRotation(t *testing.T) {
	s, _, _ := assistantHTTP(t)
	now := time.Now()
	request := contract.CartRequest{CustomerRef: "guest", Lines: []contract.Line{{ProductID: "p", VariantID: "v", Quantity: 1}}}
	token, err := s.signAssistantCart(request, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.verifyAssistantCart(token, now); err != nil {
		t.Fatal(err)
	}
	if _, err = s.verifyAssistantCart(token, now.Add(2*time.Minute)); err == nil {
		t.Fatal("expired token accepted")
	}
	s.GapchiCommerceToken = strings.Repeat("rotated", 8)
	if _, err = s.verifyAssistantCart(token, now); err == nil {
		t.Fatal("rotated token accepted")
	}
}
