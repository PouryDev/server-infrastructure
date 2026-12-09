package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/PouryDev/storefront/internal/usecase/care"
	"github.com/PouryDev/storefront/internal/usecase/identity"
)

type reviewHTTPRepository struct {
	care.Repository
	saved []shop.Review
}

func (r *reviewHTTPRepository) Atomic(ctx context.Context, f func(context.Context) error) error {
	return f(ctx)
}
func (r *reviewHTTPRepository) Product(_ context.Context, id string) (shop.Product, error) {
	if id != "p" {
		return shop.Product{}, shop.ErrNotFound
	}
	return shop.Product{ID: id, Active: true}, nil
}
func (r *reviewHTTPRepository) Purchased(context.Context, string, string) (bool, error) {
	return false, nil
}
func (r *reviewHTTPRepository) SaveReview(_ context.Context, v shop.Review) error {
	r.saved = append(r.saved, v)
	return nil
}
func (r *reviewHTTPRepository) Audit(context.Context, string, string, string) error { return nil }

func TestReviewHTTPAllowsCustomerButRequiresSessionCSRFAndUnspoofedInput(t *testing.T) {
	r := &reviewHTTPRepository{}
	s := New(Server{Origin: fixtureOrigin, Care: care.New(r), Auth: &identity.Service{Repo: sessionFixture{}}})
	m := http.NewServeMux()
	s.careRoutes(m)
	valid := `{"productId":"p","rating":5,"title":"نظر من","body":"تجربه من"}`
	for _, tc := range []struct {
		session, csrf, body string
		code                int
	}{
		{"", "", valid, 401}, {"b", "", valid, 403}, {"b", "test-csrf", valid, 201},
		{"b", "test-csrf", `{"productId":"p","rating":5,"title":"نظر","body":"متن","verifiedPurchase":true}`, 400},
		{"b", "test-csrf", `{"productId":"p","rating":5,"title":"نظر","body":"متن","status":"published"}`, 400},
		{"b", "test-csrf", `{"productId":"missing","rating":5,"title":"نظر","body":"متن"}`, 404},
		{"b", "test-csrf", `{"productId":"p","rating":6,"title":"نظر","body":"متن"}`, 400},
	} {
		q := httptest.NewRequestWithContext(t.Context(), "POST", fixtureOrigin+"/api/reviews", strings.NewReader(tc.body))
		if tc.session != "" {
			q.AddCookie(&http.Cookie{Name: "shop_session", Value: strings.Repeat(tc.session, 64)})
		}
		q.Header.Set("X-CSRF-Token", tc.csrf)
		w := httptest.NewRecorder()
		m.ServeHTTP(w, q)
		if w.Code != tc.code {
			t.Fatalf("got %d want %d: %s", w.Code, tc.code, w.Body.String())
		}
	}
	if len(r.saved) != 1 || r.saved[0].UserID != "buyer" || r.saved[0].VerifiedPurchase || r.saved[0].Status != "pending" {
		t.Fatalf("unexpected review: %+v", r.saved)
	}
}
