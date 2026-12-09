package web

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/PouryDev/storefront/internal/usecase/commerce"
	"github.com/PouryDev/storefront/internal/usecase/identity"
)

type dashboardWebRepository struct {
	serviceFixture
	calls int
}

func (r *dashboardWebRepository) Dashboard(_ context.Context, _ shop.DashboardPeriod, _ bool) (shop.Dashboard, error) {
	r.calls++
	return shop.Dashboard{Current: &shop.DashboardMetrics{Revenue: 123456}, Daily: []shop.DashboardDay{{Date: "2026-11-23", Revenue: 123456}}, Operations: shop.DashboardOperations{Processing: 2}}, nil
}

func TestDashboardHTTPBoundaryAndDisabledAnalytics(t *testing.T) {
	repo := &dashboardWebRepository{serviceFixture: serviceFixture{settings: shop.Settings{Modules: map[string]bool{"analytics": true}}}}
	s := New(Server{Origin: fixtureOrigin, App: commerce.New(repo, nil, fixtureOrigin), Auth: &identity.Service{Repo: sessionFixture{}}})
	m := http.NewServeMux()
	s.dashboardRoutes(m)
	for session, want := range map[string]int{"": http.StatusUnauthorized, "b": http.StatusForbidden, "a": http.StatusOK} {
		w := request(t, m, http.MethodGet, "/api/seller/dashboard?days=7", session)
		if w.Code != want {
			t.Fatalf("session %q: %d %s", session, w.Code, w.Body.String())
		}
		if want == http.StatusOK && (w.Header().Get("Cache-Control") != "private, no-store" || !strings.Contains(w.Body.String(), `"revenue":123456`)) {
			t.Fatalf("private dashboard response: %s", w.Body.String())
		}
	}
	before := repo.calls
	for _, invalid := range []string{"bad", "0", "100000"} {
		w := request(t, m, http.MethodGet, "/api/seller/dashboard?days="+invalid, "a")
		if w.Code != http.StatusBadRequest || repo.calls != before {
			t.Fatalf("unbounded/malformed period accepted: %s %d", invalid, w.Code)
		}
	}
	repo.settings.Modules["analytics"] = false
	w := request(t, m, http.MethodGet, "/api/seller/dashboard", "a")
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "123456") || !strings.Contains(w.Body.String(), `"current":null`) || !strings.Contains(w.Body.String(), `"processing":2`) {
		t.Fatalf("disabled report leaked or blocked operational tasks: %d %s", w.Code, w.Body.String())
	}
}
