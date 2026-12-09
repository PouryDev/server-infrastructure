package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/PouryDev/storefront/internal/usecase/commerce"
	"github.com/PouryDev/storefront/internal/usecase/identity"
)

type wishlistWebFixture struct {
	serviceFixture
	lists map[string][]string
}

func (r *wishlistWebFixture) LockCustomer(context.Context, string) error { return nil }
func (r *wishlistWebFixture) ActiveProductIDs(_ context.Context, ids []string) ([]string, error) {
	out := []string{}
	for _, p := range r.products {
		if p.Active && slices.Contains(ids, p.ID) {
			out = append(out, p.ID)
		}
	}
	return out, nil
}
func (r *wishlistWebFixture) Wishlist(_ context.Context, user string) ([]string, error) {
	return slices.Clone(r.lists[user]), nil
}
func (r *wishlistWebFixture) SaveWishlist(_ context.Context, user string, ids []string) error {
	r.lists[user] = slices.Clone(ids)
	return nil
}

func TestWishlistHTTPContract(t *testing.T) {
	r := &wishlistWebFixture{serviceFixture: serviceFixture{settings: shop.Settings{Modules: map[string]bool{"wishlist": true}}, products: []shop.Product{{ID: "coat", Active: true}}}, lists: map[string][]string{}}
	s := New(Server{Origin: fixtureOrigin, App: commerce.New(r, nil, fixtureOrigin), Auth: &identity.Service{Repo: sessionFixture{}}})
	mux := http.NewServeMux()
	s.wishlistRoutes(mux)
	call := func(method, body, session, csrf string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), method, fixtureOrigin+"/api/account/wishlist", strings.NewReader(body))
		if session != "" {
			req.AddCookie(&http.Cookie{Name: "shop_session", Value: strings.Repeat(session, 64)})
		}
		req.Header.Set("X-CSRF-Token", csrf)
		out := httptest.NewRecorder()
		mux.ServeHTTP(out, req)
		return out
	}
	if out := call("GET", "", "", ""); out.Code != 401 {
		t.Fatalf("guest access: %d", out.Code)
	}
	if out := call("POST", `{"productIds":["coat"]}`, "b", ""); out.Code != 403 {
		t.Fatalf("missing CSRF: %d", out.Code)
	}
	if out := call("GET", "", "b", ""); out.Code != 200 || strings.TrimSpace(out.Body.String()) != "[]" {
		t.Fatalf("empty list: %d %s", out.Code, out.Body.String())
	}
	if out := call("POST", `{"productIds":["coat"]}`, "b", "test-csrf"); out.Code != 200 || strings.TrimSpace(out.Body.String()) != `["coat"]` {
		t.Fatalf("save: %d %s", out.Code, out.Body.String())
	}
	if out := call("GET", "", "a", ""); out.Code != 200 || strings.TrimSpace(out.Body.String()) != "[]" {
		t.Fatalf("cross-account list: %d %s", out.Code, out.Body.String())
	}
	for _, body := range []string{`{}`, `{"productIds":null}`, `{"productIds":["coat"],"userId":"owner"}`, `{"productIds":["missing"]}`} {
		if out := call("POST", body, "b", "test-csrf"); out.Code != 400 {
			t.Fatalf("invalid replacement %s: %d", body, out.Code)
		}
	}
	r.settings.Modules["wishlist"] = false
	for _, method := range []string{"GET", "POST"} {
		if out := call(method, `{"productIds":[]}`, "b", "test-csrf"); out.Code != 403 {
			t.Fatalf("disabled %s: %d", method, out.Code)
		}
	}
}
