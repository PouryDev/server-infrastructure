package commerce

import (
	"context"
	"time"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

type dashboardStore interface {
	Dashboard(context.Context, shop.DashboardPeriod, bool) (shop.Dashboard, error)
}

// Dashboard keeps operational tasks available even when optional visitor and
// sales reports are disabled. Revenue is derived from verified paid orders.
func (s *Service) Dashboard(ctx context.Context, u shop.User, days int) (shop.Dashboard, error) {
	if !u.CanManage() {
		return shop.Dashboard{}, shop.ErrForbidden
	}
	if days != 7 && days != 30 && days != 90 {
		return shop.Dashboard{}, shop.ErrInvalid
	}
	settings, err := s.Settings(ctx)
	if err != nil {
		return shop.Dashboard{}, err
	}
	repo, ok := s.repo.(dashboardStore)
	if !ok {
		return shop.Dashboard{}, shop.ErrNotFound
	}
	period, err := dashboardPeriod(time.Now(), days)
	if err != nil {
		return shop.Dashboard{}, err
	}
	out, err := repo.Dashboard(ctx, period, settings.Modules["analytics"])
	if !settings.Modules["analytics"] {
		out.Current, out.Previous = nil, nil
		out.Daily = []shop.DashboardDay{}
		out.TopProducts = []shop.DashboardProduct{}
		out.Categories = []shop.DashboardCategory{}
		out.Gateways = []shop.DashboardGateway{}
	}
	out.Days, out.Timezone, out.Period = days, "Asia/Tehran", period
	out.AnalyticsEnabled = settings.Modules["analytics"]
	out.ConversionDefinition = "paid-orders / placed-orders"
	out.RevenueDefinition = "verified paid order totals, including delivery, after discounts; canceled/refunded orders excluded"
	out.ProductRevenueNote = "قیمت کالاها پیش از تخفیف سطح سفارش؛ تعداد بر اساس سفارش‌های پرداخت‌شده"
	return out, err
}

func dashboardPeriod(now time.Time, days int) (shop.DashboardPeriod, error) {
	zone, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		return shop.DashboardPeriod{}, err
	}
	now = now.In(zone)
	from := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, zone).AddDate(0, 0, 1-days)
	return shop.DashboardPeriod{From: from, To: now, PreviousFrom: from.AddDate(0, 0, -days), PreviousTo: now.AddDate(0, 0, -days)}, nil
}
