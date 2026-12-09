package bootstrap

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"time"

	"github.com/PouryDev/storefront/internal/adapter/store"
	"github.com/PouryDev/storefront/internal/domain/shop"
)

// This fixture is explicitly selected only for a local demo instance. It is
// additive: restarting a demo never resets edited products, prices or stock.
//
//go:embed demofixtures/banimode.json
var banimodeCatalog []byte

func seedBanimodeCatalog(ctx context.Context, r *store.Store) error {
	var products []shop.Product
	if err := json.Unmarshal(banimodeCatalog, &products); err != nil {
		return err
	}
	for i, p := range products {
		if _, err := r.Product(ctx, p.ID); err == nil {
			continue
		} else if !errors.Is(err, shop.ErrNotFound) {
			return err
		}
		if len(p.Tags) == 0 {
			p.Tags = []string{"کالای نمونه"}
			if i < 10 {
				p.Tags = append(p.Tags, "پیشنهاد روز")
			}
		}
		if err := p.Validate(); err != nil {
			return err
		}
		if err := r.SaveProduct(ctx, p); err != nil {
			return err
		}
	}
	if err := seedBanimodeTaxonomy(ctx, r); err != nil {
		return err
	}
	settings, err := r.Settings(ctx, true)
	if err != nil {
		return err
	}
	// Collections are merchandising data, not a page builder. Existing merchant
	// collections are retained even when the fixture is deliberately enabled.
	if len(settings.Collections) == 0 {
		settings.Collections = []shop.Collection{
			{ID: "bm-amazing", Slug: "amazing", Name: "شگفت‌انگیزها", Description: "پیشنهادهای شگفت‌انگیز امروز", Image: "/assets/images/section-bestsellers.jpg", ProductIDs: []string{"bm-457858", "bm-510065", "bm-508889", "bm-593197", "bm-565367", "bm-536552", "bm-525374", "bm-561455", "bm-520961", "bm-487285"}, Active: true, Position: 0},
			{ID: "bm-men", Slug: "men", Name: "لباس مردانه", Description: "انتخاب تازه برای استایل روزمره", Image: "/assets/images/category-1.png", Mode: "automatic", Rule: shop.CollectionRule{Categories: []string{"لباس مردانه"}, Match: "all"}, Active: true, Position: 1},
			{ID: "bm-women", Slug: "women", Name: "لباس زنانه", Description: "از لباس روزمره تا مهمانی", Image: "/assets/images/category-2.png", Mode: "automatic", Rule: shop.CollectionRule{Categories: []string{"لباس زنانه"}, Match: "all"}, Active: true, Position: 2},
			{ID: "bm-home", Slug: "home", Name: "لوازم خانه", Description: "هر آنچه خانه شما نیاز دارد", Image: "/assets/images/category-6.png", Mode: "automatic", Rule: shop.CollectionRule{Categories: []string{"لوازم خانه"}, Match: "all"}, Active: true, Position: 3},
		}
		settings.Revision++
		if err = r.SaveSettings(ctx, settings); err != nil {
			return err
		}
	}
	campaigns, err := r.Campaigns(ctx, false)
	if err != nil {
		return err
	}
	for _, campaign := range campaigns {
		if campaign.ID == "bm-welcome" {
			return seedBanimodeActivity(ctx, r)
		}
	}
	now := time.Now().UTC()
	if err = r.SaveCampaign(ctx, shop.Discount{ID: "bm-welcome", Code: "BANI10", Name: "خوش‌آمدگویی اولین خرید", Kind: "percent", Value: 10, Cap: 2_000_000, MinSubtotal: 5_000_000, FirstOrder: true, PerCustomer: 1, Active: true, StartsAt: now.Add(-time.Hour), EndsAt: now.AddDate(1, 0, 0)}); err != nil {
		return err
	}
	return seedBanimodeActivity(ctx, r)
}
