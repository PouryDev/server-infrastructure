package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/PouryDev/storefront/internal/adapter/store"
	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/google/uuid"
)

func demoHistoryOrderID(day, index int) string {
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte(fmt.Sprintf("storefront-banimode-history-v1/%d/%d", day, index))).String()
}

// seedBanimodeActivity runs only inside the opt-in local demo's seed transaction.
// Historical sample orders never reserve today's stock or call a payment provider.
// The first order is a transaction marker: restarts never renew this history.
func seedBanimodeActivity(ctx context.Context, repo *store.Store) error {
	if _, err := repo.Order(ctx, demoHistoryOrderID(1, 0), false); err == nil {
		return nil
	} else if !errors.Is(err, shop.ErrNotFound) {
		return err
	}
	buyer, err := repo.UserByPhone(ctx, "+989120000103")
	newBuyer := errors.Is(err, shop.ErrNotFound)
	if err != nil && !newBuyer {
		return err
	}
	if newBuyer {
		buyer = shop.User{ID: "bm-demo-customer", Phone: "+989120000103", Name: "مشتری نمونه", Role: "customer"}
		if err = repo.SaveUser(ctx, buyer); err != nil {
			return err
		}
	}
	products, err := repo.Products(ctx)
	if err != nil {
		return err
	}
	usable := []shop.Product{}
	for _, p := range products {
		if p.Active && len(p.Variants) > 0 {
			usable = append(usable, p)
		}
	}
	if len(usable) == 0 {
		return nil
	}
	tehran, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		return err
	}
	now := time.Now().In(tehran)
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, tehran)
	events := []shop.Event{}
	address := shop.Address{Name: buyer.Name, Phone: buyer.Phone, Province: "تهران", City: "تهران", Street: "خیابان نمونه، پلاک ۱ — نشانی نمایشی", Postal: "1111111111"}
	for day := 1; day <= 28; day++ {
		at := dayStart.AddDate(0, 0, -day).Add(12 * time.Hour)
		for index := 0; index < 1+day%3; index++ {
			p := usable[(day+index)%len(usable)]
			v := p.Variants[0]
			quantity := 1 + (day+index)%2
			subtotal := v.Price * int64(quantity)
			discount := int64(0)
			if day%4 == 0 {
				discount = subtotal / 10
			}
			id := demoHistoryOrderID(day, index)
			o := shop.Order{ID: id, UserID: buyer.ID, Key: fmt.Sprintf("bm-history-v1-%02d-%d", day, index), Phone: buyer.Phone, Status: "completed", PaymentStatus: "paid", Gateway: "demo", Reference: "DEMO-HISTORY", CreatedAt: at.UTC(), ExpiresAt: at.Add(15 * time.Minute).UTC(), Address: address,
				CustomerNote: "سفارش نمونه برای بررسی امکانات فروشگاه؛ پرداخت واقعی ندارد.",
				Quote:        shop.Quote{Lines: []shop.OrderLine{{ProductID: p.ID, VariantID: v.ID, Slug: p.Slug, Category: p.Category, Brand: p.Brand, Name: p.Name, Variant: v.Name, Price: v.Price, Quantity: quantity, Attachments: []string{}, Rules: []shop.AttachmentRule{}}}, Subtotal: subtotal, Discount: discount, Shipping: 850000, Total: subtotal - discount + 850000, Campaigns: []string{}, Gateways: []shop.Gateway{}}}
			if day%7 == 0 && index == 1 {
				o.Status, o.PaymentStatus = "canceled", "failed"
			}
			if err = repo.SaveOrder(ctx, o); err != nil {
				return err
			}
		}
		for visitor := 0; visitor < 14+(day*7)%20; visitor++ {
			session := fmt.Sprintf("bm-demo-v1-%02d-%02d", day, visitor)
			p := usable[(day+visitor)%len(usable)]
			for _, kind := range []string{"page_view", "product_view"} {
				events = append(events, shop.Event{Kind: kind, ProductID: p.ID, Session: session, Source: "demo-fixture", Campaign: "داده نمونه", At: at.Add(time.Duration(visitor) * time.Minute).UTC()})
			}
			if visitor%4 == 0 {
				events = append(events, shop.Event{Kind: "add_to_cart", ProductID: p.ID, Session: session, Source: "demo-fixture", Campaign: "داده نمونه", At: at.UTC()})
			}
			if visitor%7 == 0 {
				events = append(events, shop.Event{Kind: "begin_checkout", ProductID: p.ID, Session: session, Source: "demo-fixture", Campaign: "داده نمونه", At: at.UTC()})
			}
		}
	}
	if err = repo.SeedDemoActivity(ctx, events); err != nil {
		return err
	}
	if newBuyer {
		if err = repo.SaveAddress(ctx, buyer.ID, shop.SavedAddress{ID: "bm-demo-address", Label: "نشانی نمونه", Default: true, Address: address}); err != nil {
			return err
		}
		return repo.SaveWishlist(ctx, buyer.ID, []string{usable[0].ID})
	}
	return nil
}
