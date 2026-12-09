package bootstrap

import (
	"testing"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

func TestDemoBannerInitializationPreservesIntentionalRemovalAndEdits(t *testing.T) {
	s := shop.Settings{}
	if !initializeDemoBanners(&s) || len(s.Banners) != 11 {
		t.Fatal("legacy demo banner list was not initialized")
	}
	for _, banner := range s.Banners {
		if err := banner.Validate(); err != nil {
			t.Fatalf("%s: %v", banner.ID, err)
		}
	}
	s.Banners[0].Alt = "ویرایش فروشنده"
	if initializeDemoBanners(&s) || s.Banners[0].Alt != "ویرایش فروشنده" {
		t.Fatal("restart overwrote a seller banner edit")
	}
	s.Banners = []shop.PromoBanner{}
	if initializeDemoBanners(&s) || s.Banners == nil || len(s.Banners) != 0 {
		t.Fatal("restart refilled an intentionally empty banner list")
	}
}
