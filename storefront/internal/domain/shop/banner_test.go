package shop

import "testing"

func TestPromoBannerOnlyAcceptsLocalImagesAndInternalNavigation(t *testing.T) {
	valid := PromoBanner{ID: "winter-1", Image: "/assets/images/hero-1.jpg", MobileImage: "/media/mobile", Alt: "کالکشن زمستان", Href: "/shop?brand=Winter", Active: true}
	if err := valid.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, href := range []string{"javascript:alert(1)", "data:text/html,script", "https://evil.example", "//evil.example/path", "/\\evil.example", "/%5cevil.example", "/%2f%2fevil.example", "/shop?q=%0aInjected", "/shop?q=%5c", "/shop\nInjected", "/shop\x00"} {
		b := valid
		b.Href = href
		if b.Validate() == nil {
			t.Errorf("unsafe banner link accepted: %q", href)
		}
	}
	for _, image := range []string{"https://evil.example/banner.jpg", "//evil.example/banner.jpg", "javascript:alert(1)", "/elsewhere/image.jpg"} {
		b := valid
		b.Image = image
		if b.Validate() == nil {
			t.Errorf("nonlocal banner image accepted: %q", image)
		}
	}
	s := Settings{Banners: []PromoBanner{valid, valid}}
	if s.Validate() == nil {
		t.Fatal("duplicate banner IDs accepted")
	}
}

func TestStorefrontOnlyExposesActiveBanners(t *testing.T) {
	s := Settings{Banners: []PromoBanner{{ID: "draft", Active: false}, {ID: "published", Active: true}}}
	if got := s.Storefront().Banners; len(got) != 1 || got[0].ID != "published" {
		t.Fatalf("public banners: %+v", got)
	}
	if len(s.Seller().Banners) != 2 || len(s.Public().Banners) != 2 {
		t.Fatal("management view lost draft banners")
	}
	if got := (Settings{}).Storefront().Banners; got == nil || len(got) != 0 {
		t.Fatal("no banners must be an empty public array")
	}
}
