package bootstrap

import (
	"context"

	"github.com/PouryDev/storefront/internal/adapter/store"
	"github.com/PouryDev/storefront/internal/domain/shop"
)

// Only the explicitly selected Banimode fixture receives these public reference
// images. Merchant uploads and taxonomy visibility are never overwritten.
func seedBanimodeTaxonomy(ctx context.Context, r *store.Store) error {
	categories, err := r.Categories(ctx)
	if err != nil {
		return err
	}
	categoryImages := map[string]string{
		"لباس مردانه":      "/assets/images/category-1.png",
		"لباس زنانه":       "/assets/images/category-2.png",
		"محصولات بچه گانه": "/assets/images/category-3.png",
		"لوازم خانه":       "/assets/images/category-6.png",
	}
	for _, category := range categories {
		if image := categoryImages[shop.NormalizeCatalogLabel(category.Name)]; category.Image == "" && image != "" {
			category.Image = image
			if _, err = r.SaveCategory(ctx, category); err != nil {
				return err
			}
		}
	}
	brands, err := r.Brands(ctx)
	if err != nil {
		return err
	}
	brandImages := map[string]string{
		"ام جی اس": "brand-2008.jpg", "سرژه": "brand-305.jpg", "پیانو": "brand-321.jpg",
		"مندوست": "brand-3796.jpg", "تولین": "brand-3914.jpg", "سیلور کراست": "brand-4324.jpg",
		"تولیکا": "brand-447.jpg", "برند پی لس": "brand-473.jpg", "سوپردرای": "brand-488.jpg",
		"فلاویا": "brand-738.jpg", "آر ان اس": "brand-82.jpg", "بانی مد": "logo.svg",
	}
	for _, brand := range brands {
		if image := brandImages[shop.NormalizeCatalogLabel(brand.Name)]; brand.Logo == "" && image != "" {
			brand.Logo = "/assets/images/" + image
			if _, err = r.SaveBrand(ctx, brand); err != nil {
				return err
			}
		}
	}
	return nil
}
