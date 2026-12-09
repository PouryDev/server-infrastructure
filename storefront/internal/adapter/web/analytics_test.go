package web

import (
	"context"
	"encoding/csv"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/PouryDev/storefront/internal/usecase/commerce"
)

type reportExportFixture struct {
	*serviceFixture
	period shop.DashboardPeriod
}

func (f *reportExportFixture) Dashboard(_ context.Context, period shop.DashboardPeriod, _ bool) (shop.Dashboard, error) {
	f.period = period
	return shop.Dashboard{Current: &shop.DashboardMetrics{Orders: 2, Paid: 1, Revenue: 123000}, Daily: []shop.DashboardDay{{Date: "2026-11-23", Revenue: 123000}}}, nil
}

func TestCSVExportUsesDashboardSnapshotAndModuleBoundary(t *testing.T) {
	repo := &reportExportFixture{serviceFixture: &serviceFixture{settings: shop.Settings{Modules: map[string]bool{"analytics": true}}}}
	s := &Server{App: commerce.New(repo, nil, fixtureOrigin)}
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/seller/analytics.csv?days=7", nil)
	w := httptest.NewRecorder()
	s.analyticsCSV(w, r, shop.User{ID: "seller", Role: "seller"})
	if w.Code != http.StatusOK || repo.period.From.Location().String() != "Asia/Tehran" || repo.period.From.Hour() != 0 {
		t.Fatalf("export period: %d %+v", w.Code, repo.period)
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(w.Body.String(), "\ufeff"))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, row := range rows {
		if row[0] == "فروش پرداخت‌شده" && row[1] == "123000" && row[2] == "ریال" {
			found = true
		}
	}
	if !found {
		t.Fatal("export totals differ from the dashboard source")
	}
	repo.settings.Modules["analytics"] = false
	w = httptest.NewRecorder()
	s.analyticsCSV(w, r, shop.User{ID: "seller", Role: "seller"})
	if w.Code != http.StatusForbidden {
		t.Fatal("export bypassed the disabled analytics module")
	}
}
