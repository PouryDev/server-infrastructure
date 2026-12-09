package commerce

import (
	"context"
	"testing"
	"time"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

type dashboardRepository struct {
	*merchandisingRepo
	enabled bool
	calls   int
}

func (r *dashboardRepository) Dashboard(_ context.Context, _ shop.DashboardPeriod, enabled bool) (shop.Dashboard, error) {
	r.calls++
	r.enabled = enabled
	return shop.Dashboard{Daily: []shop.DashboardDay{}, Operations: shop.DashboardOperations{Processing: 2}}, nil
}

func TestDashboardPeriodUsesTehranCalendarAndEqualElapsedComparison(t *testing.T) {
	now := time.Date(2026, 11, 23, 21, 15, 0, 0, time.UTC) // already tomorrow in Tehran
	p, err := dashboardPeriod(now, 7)
	if err != nil || p.From.Format("2006-01-02 15:04 -0700") != "2026-11-18 00:00 +0330" || p.To.Format("2006-01-02") != "2026-11-24" {
		t.Fatalf("calendar period: %+v %v", p, err)
	}
	if p.To.Sub(p.From) != p.PreviousTo.Sub(p.PreviousFrom) || p.PreviousTo.Format("15:04") != p.To.Format("15:04") {
		t.Fatal("comparison has a different elapsed duration")
	}
}

func TestDashboardRequiresManagerButKeepsOperationalTasksWithoutAnalytics(t *testing.T) {
	_, base := merchandisingFixture()
	r := &dashboardRepository{merchandisingRepo: base}
	s := New(r, nil, "https://store.example")
	if _, err := s.Dashboard(t.Context(), shop.User{ID: "buyer", Role: "customer"}, 30); err != shop.ErrForbidden || r.calls != 0 {
		t.Fatal("customer queried private dashboard")
	}
	manager := shop.User{ID: "seller", Role: "seller"}
	if _, err := s.Dashboard(t.Context(), manager, 10000); err != shop.ErrInvalid || r.calls != 0 {
		t.Fatal("unbounded dashboard period accepted")
	}
	out, err := s.Dashboard(t.Context(), manager, 7)
	if err != nil || out.AnalyticsEnabled || r.enabled || out.Operations.Processing != 2 || out.Timezone != "Asia/Tehran" {
		t.Fatalf("disabled analytics operational dashboard: %+v %v", out, err)
	}
	base.settings.Modules["analytics"] = true
	out, err = s.Dashboard(t.Context(), manager, 90)
	if err != nil || !out.AnalyticsEnabled || !r.enabled || out.Days != 90 {
		t.Fatalf("enabled dashboard: %+v %v", out, err)
	}
}
