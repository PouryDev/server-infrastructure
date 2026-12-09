package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/PouryDev/storefront/internal/usecase/commerce"
	"github.com/PouryDev/storefront/internal/usecase/identity"
)

func TestShipmentAPIAcceptsOmittedDetails(t *testing.T) {
	for _, kind := range []string{"shipping", "courier", "pickup"} {
		for _, body := range []string{`{}`, `{"carrier":"","trackingCode":"","note":""}`, `{"note":"یادداشت"}`, `{"trackingCode":"ABC123"}`} {
			t.Run(kind+"/"+body, func(t *testing.T) {
				repo := &serviceFixture{order: shop.Order{ID: "order", Status: "processing", PaymentStatus: "paid", Quote: shop.Quote{Delivery: shop.DeliveryQuote{Kind: kind}}}}
				handler := fixtureHandler(repo, nil, false)
				req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, fixtureOrigin+"/api/seller/orders/order/shipment", strings.NewReader(body))
				req.AddCookie(&http.Cookie{Name: "shop_session", Value: strings.Repeat("a", 64)})
				req.Header.Set("Origin", fixtureOrigin)
				req.Header.Set("X-CSRF-Token", "test-csrf")
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, req)
				want := "shipped"
				if kind == "pickup" {
					want = "ready_for_pickup"
				}
				if w.Code != http.StatusOK || repo.order.Status != want || repo.order.Shipment.ShippedAt.IsZero() {
					t.Fatalf("optional details rejected: HTTP %d: %s", w.Code, w.Body.String())
				}
			})
		}
	}
}

func TestNotificationOrderLinkRequiresManagerAndResolvesOutsidePage(t *testing.T) {
	const id = "40000000-0000-4000-8000-000000000001"
	repo := &serviceFixture{order: shop.Order{ID: id, UserID: "a-different-buyer", GatewayConfig: shop.Gateway{Credential: "private-gateway-secret"}}}
	s := New(Server{Origin: fixtureOrigin, App: commerce.New(repo, nil, fixtureOrigin), Auth: &identity.Service{Repo: sessionFixture{}}})
	m := http.NewServeMux()
	s.managementPageRoutes(m)
	for session, want := range map[string]int{"": http.StatusUnauthorized, "b": http.StatusForbidden, "a": http.StatusOK} {
		w := request(t, m, http.MethodGet, "/api/seller/orders/"+id, session)
		if w.Code != want || w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatalf("manager order boundary: session=%q status=%d", session, w.Code)
		}
		if strings.Contains(w.Body.String(), "private-gateway-secret") {
			t.Fatal("payment credentials escaped through order detail")
		}
		if w.Code == http.StatusOK {
			var order shop.Order
			if err := json.Unmarshal(w.Body.Bytes(), &order); err != nil || order.ID != id {
				t.Fatal("notification target order was not returned")
			}
		}
	}
	for _, missingID := range []string{"not-a-uuid", "40000000-0000-4000-8000-000000000002"} {
		if w := request(t, m, http.MethodGet, "/api/seller/orders/"+missingID, "a"); w.Code != http.StatusNotFound {
			t.Fatal("missing orders must offer a recoverable not-found response")
		}
	}
	if _, err := s.App.ManagementOrder(t.Context(), shop.User{ID: "buyer", Role: "customer"}, id); err != shop.ErrForbidden {
		t.Fatal("application boundary allowed a customer to inspect another buyer's order")
	}
}
