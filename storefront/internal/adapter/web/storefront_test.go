package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/PouryDev/storefront/internal/usecase/commerce"
	"github.com/PouryDev/storefront/internal/usecase/identity"
)

type adminSessionFixture struct{ sessionFixture }

func (f adminSessionFixture) Session(ctx context.Context, digest string) (shop.User, string, error) {
	if digest == identity.Hash(strings.Repeat("c", 64)) {
		return shop.User{ID: "admin", Role: "admin"}, "test-csrf", nil
	}
	return f.sessionFixture.Session(ctx, digest)
}

func storefrontFixture(repo *serviceFixture) http.Handler {
	s := New(Server{Origin: fixtureOrigin, App: commerce.New(repo, nil, fixtureOrigin), Auth: &identity.Service{Repo: adminSessionFixture{}}})
	m := http.NewServeMux()
	s.storefrontRoutes(m)
	return m
}

func TestAdministratorSettingsBoundary(t *testing.T) {
	h := storefrontFixture(&serviceFixture{settings: shop.Settings{Name: "Store", Gateways: []shop.Gateway{{Credential: "private-gateway"}}, Torob: shop.TorobSettings{WebhookToken: "private-torob"}, SnappShop: shop.MarketplaceSettings{Token: "private-snappshop"}}})
	for session, want := range map[string]int{"": http.StatusUnauthorized, "a": http.StatusForbidden, "b": http.StatusForbidden, "c": http.StatusOK} {
		w := request(t, h, http.MethodGet, "/api/admin/settings", session)
		if w.Code != want {
			t.Errorf("role %s: %d, want %d", session, w.Code, want)
		}
		for _, secret := range []string{"private-gateway", "private-torob", "private-snappshop"} {
			if strings.Contains(w.Body.String(), secret) {
				t.Fatal("admin settings leaked credential")
			}
		}
	}
	w := request(t, h, http.MethodPost, "/api/admin/settings", "a")
	if w.Code != http.StatusForbidden {
		t.Fatalf("seller posted admin configuration: %d", w.Code)
	}
}

func TestPublicStorefrontAndCollectionModule(t *testing.T) {
	r := &serviceFixture{settings: shop.Settings{Name: "Store", GapchiURL: "https://chat.example/widget", Modules: map[string]bool{}, Collections: []shop.Collection{{ID: "winter", Slug: "winter", Active: true}}}}
	h := storefrontFixture(r)
	w := request(t, h, http.MethodGet, "/api/storefront", "")
	var result struct {
		Settings    shop.Settings     `json:"settings"`
		Collections []shop.Collection `json:"collections"`
	}
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Collections == nil || len(result.Collections) != 0 || result.Settings.GapchiURL != "" {
		t.Fatalf("public settings: %d %s", w.Code, w.Body.String())
	}
	w = request(t, h, http.MethodGet, "/api/collections/winter", "")
	if w.Code != http.StatusNotFound {
		t.Fatalf("disabled collection visible: %d", w.Code)
	}
	w = request(t, h, http.MethodGet, "/api/seller/collections", "a")
	if w.Code != http.StatusForbidden {
		t.Fatalf("disabled seller collections: %d", w.Code)
	}
}

func TestMarketplaceExportRequiresAdministratorConfiguredToken(t *testing.T) {
	r := &serviceFixture{settings: shop.Settings{SnappShop: shop.MarketplaceSettings{Enabled: true, Token: "test-export-token-private"}}, products: []shop.Product{{ID: "coat", Slug: "coat", Name: "Coat", Active: true, Variants: []shop.Variant{{ID: "coat-m", Price: 100000, Stock: 3}}}, {ID: "draft", Active: false}}}
	h := storefrontFixture(r)
	for _, token := range []string{"", "wrong", "test-export-token-private"} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, fixtureOrigin+"/api/integrations/snappshop/catalog", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		want := http.StatusUnauthorized
		if token == r.settings.SnappShop.Token {
			want = http.StatusOK
		}
		if w.Code != want {
			t.Fatalf("export returned %d want %d", w.Code, want)
		}
		if want == http.StatusOK && (!strings.Contains(w.Body.String(), "coat-m") || strings.Contains(w.Body.String(), "draft") || strings.Contains(w.Body.String(), r.settings.SnappShop.Token)) {
			t.Fatalf("invalid export: %s", w.Body.String())
		}
	}
}

func TestGatewayOptionsAreAdministratorOnly(t *testing.T) {
	h := storefrontFixture(&serviceFixture{})
	for session, want := range map[string]int{"": http.StatusUnauthorized, "a": http.StatusForbidden, "b": http.StatusForbidden, "c": http.StatusOK} {
		w := request(t, h, http.MethodGet, "/api/admin/gateways/options", session)
		if w.Code != want {
			t.Fatalf("session %s: %d", session, w.Code)
		}
	}
}
