package commerce

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

type Offer struct {
	Benefit string
	Code    string
	Name    string
	Terms   string
}

func (s *Service) Offers(ctx context.Context, u shop.User) ([]Offer, error) {
	out := []Offer{}
	settings, err := s.Settings(ctx)
	if err != nil || !settings.Modules["discounts"] {
		return out, err
	}
	campaigns, err := s.repo.Campaigns(ctx, false)
	if err != nil {
		return out, err
	}
	now := time.Now()
	for _, c := range campaigns {
		if ((c.Kind == "percent" || c.Kind == "fixed") && c.Value <= 0) || !c.Active || c.Automatic || c.Code == "" || now.Before(c.StartsAt) || (!c.EndsAt.IsZero() && !now.Before(c.EndsAt)) || (len(c.Phones) > 0 && !slices.Contains(c.Phones, u.Phone)) {
			continue
		}
		all, own, prior, err := s.repo.Uses(ctx, c.ID, u.ID)
		if err != nil {
			return out, err
		}
		if (c.Limit > 0 && all >= c.Limit) || (c.PerCustomer > 0 && own >= c.PerCustomer) || (c.FirstOrder && prior > 0) {
			continue
		}
		terms := []string{}
		if c.FirstOrder {
			terms = append(terms, "ویژهٔ اولین خرید")
		}
		if c.MinSubtotal > 0 {
			terms = append(terms, fmt.Sprintf("حداقل خرید %d تومان", c.MinSubtotal/10))
		}
		if c.MinQuantity > 0 {
			terms = append(terms, fmt.Sprintf("حداقل %d کالا", c.MinQuantity))
		}
		if len(c.Products)+len(c.Variants) > 0 {
			terms = append(terms, "برای کالاهای منتخب")
		}
		if c.Cap > 0 {
			terms = append(terms, fmt.Sprintf("سقف تخفیف %d تومان", c.Cap/10))
		}
		terms = append(terms, "اعتبار و مبلغ نهایی در تکمیل سفارش بررسی می‌شود")
		benefit := c.Name
		switch c.Kind {
		case "percent":
			benefit = fmt.Sprintf("%d٪ تخفیف", c.Value)
		case "fixed":
			benefit = fmt.Sprintf("%d تومان تخفیف", c.Value/10)
		case "shipping":
			benefit = "تخفیف هزینهٔ ارسال"
		case "buy_x_get_y":
			benefit = fmt.Sprintf("خرید %d + %d هدیه", c.BuyQuantity, c.FreeQuantity)
		}
		if c.FirstOrder {
			benefit += " برای اولین خرید"
		}
		out = append(out, Offer{Benefit: benefit, Code: c.Code, Name: c.Name, Terms: strings.Join(terms, " · ")})
		if len(out) == 3 {
			break
		}
	}
	return out, nil
}
