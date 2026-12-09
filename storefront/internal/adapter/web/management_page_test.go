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

type managementWebFixture struct{ *serviceFixture }

func (*managementWebFixture) ManagementProductsPage(_ context.Context, q shop.ManagementQuery) (shop.ManagementProductsPage, error) {
	return shop.ManagementProductsPage{Products: []shop.Product{}, ManagementPage: shop.ManagementPage{Page: q.Page, Limit: q.Limit, Total: 501, HasMore: true}}, nil
}
func (*managementWebFixture) ManagementOrdersPage(_ context.Context, q shop.ManagementQuery) (shop.ManagementOrdersPage, error) {
	return shop.ManagementOrdersPage{Orders: []shop.Order{}, ManagementPage: shop.ManagementPage{Page: q.Page, Limit: q.Limit, Total: 501, HasMore: true}}, nil
}

func TestManagementPagesRequireRoleAndBoundQueries(t *testing.T) {
	r := &managementWebFixture{serviceFixture: &serviceFixture{}}
	s := New(Server{Origin: fixtureOrigin, App: commerce.New(r, nil, fixtureOrigin), Auth: &identity.Service{Repo: sessionFixture{}}})
	m := http.NewServeMux()
	s.managementPageRoutes(m)
	for _, path := range []string{"/api/seller/products/page", "/api/seller/orders/page"} {
		for session, want := range map[string]int{"": http.StatusUnauthorized, "b": http.StatusForbidden, "a": http.StatusOK} {
			w := request(t, m, http.MethodGet, path+"?page=2&limit=25", session)
			if w.Code != want || w.Header().Get("Cache-Control") != "private, no-store" {
				t.Fatalf("role/page boundary %s %s: %d", path, session, w.Code)
			}
		}
		for _, q := range []string{"page=0", "page=100001", "limit=101", "limit=x", "status=sql-injection", "q=" + strings.Repeat("a", 201)} {
			w := request(t, m, http.MethodGet, path+"?"+q, "a")
			if w.Code != http.StatusBadRequest {
				t.Fatalf("invalid query %s: %d", q, w.Code)
			}
		}
	}
	q, err := managementQuery(httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/seller/orders/page?status=ready_for_pickup", nil), "orders")
	if err != nil || q.Page != 1 || q.Limit != 25 {
		t.Fatal("valid operational status rejected")
	}
}

func TestManagementOrderPaymentScope(t *testing.T) {
	for _, tc := range []struct {
		query, want string
		invalid     bool
	}{
		{"", "paid", false},
		{"payment=paid", "paid", false},
		{"payment=unpaid&status=awaiting_payment", "unpaid", false},
		{"payment=all", "", true},
		{"payment=sql-injection", "", true},
	} {
		q, err := managementQuery(httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/seller/orders/page?"+tc.query, nil), "orders")
		if tc.invalid {
			if err == nil {
				t.Fatalf("invalid scope accepted: %s", tc.query)
			}
			continue
		}
		if err != nil || q.Payment != tc.want {
			t.Fatalf("payment scope %q: %#v %v", tc.query, q, err)
		}
	}
}
