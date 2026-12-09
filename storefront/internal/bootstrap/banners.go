package bootstrap

import (
	"context"
	"fmt"
	"net/url"

	"github.com/PouryDev/storefront/internal/adapter/store"
	"github.com/PouryDev/storefront/internal/domain/shop"
)

func banimodeBanners() []shop.PromoBanner {
	names := []string{"تارا", "دیجی‌پی", "ترب‌پی", "تولین", "چرم مشهد", "بالون", "ایران طب", "للونانسی", "نیل کوک", "پیرکاردین", "جین وست"}
	items := make([]shop.PromoBanner, 0, len(names))
	for i, name := range names {
		href := "/shop"
		if i > 2 {
			href += "?brand=" + url.QueryEscape(name)
		}
		items = append(items, shop.PromoBanner{ID: fmt.Sprintf("reference-%d", i+1), Image: fmt.Sprintf("/assets/images/hero-%d.jpg", i+1), MobileImage: fmt.Sprintf("/assets/images/mobile-hero-%d.jpg", i+1), Alt: name, Href: href, Active: true})
	}
	return items
}

// A missing/null list denotes a store created before fixed banners existed.
// Saving an empty list through Branding records an intentional removal.
func initializeDemoBanners(settings *shop.Settings) bool {
	if settings.Banners != nil {
		return false
	}
	settings.Banners = banimodeBanners()
	return true
}

func seedDemoBanners(ctx context.Context, r *store.Store) error {
	settings, err := r.Settings(ctx, true)
	if err != nil {
		return err
	}
	if !initializeDemoBanners(&settings) {
		return nil
	}
	settings.Revision++
	return r.SaveSettings(ctx, settings)
}
