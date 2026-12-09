package web

import (
	"bytes"
	"strings"
	"testing"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

func TestHamidInitialHTMLHasItsOwnHeroAndShoppableProducts(t *testing.T) {
	view := ssrView{Kind: "home", Template: "hamid-diamond", Banner: &shop.PromoBanner{Image: "/assets/shirt.jpg", MobileImage: "/assets/shirt-mobile.jpg", Href: "/shop", Alt: "انتخاب تازه"}, Cards: []ssrCard{{Name: "لباس زنانه", Image: "/assets/product.jpg", URL: "/products/sample", Price: "۹۸۶٬۴۰۰", Available: true}}}
	var body bytes.Buffer
	if err := hamidSSRTemplate.Execute(&body, view); err != nil {
		t.Fatal(err)
	}
	html := body.String()
	for _, fragment := range []string{"hamid-home", "hd-cover", "hd-lead-grid", "hd-editorial-card", "۹۸۶٬۴۰۰", `loading="eager"`, `srcset="/assets/shirt-mobile.jpg"`} {
		if !strings.Contains(html, fragment) {
			t.Fatalf("missing %s from initial Hamid HTML", fragment)
		}
	}
	if strings.Contains(html, `class="winner"`) || strings.Contains(html, "برگ برنده") {
		t.Fatal("Hamid must not show the classic winner promotion")
	}
	if err := (shop.Theme{Template: "hamid-diamond"}).Defaults().Validate(); err != nil {
		t.Fatal(err)
	}
}
