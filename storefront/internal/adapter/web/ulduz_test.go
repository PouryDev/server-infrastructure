package web

import (
	"bytes"
	"strings"
	"testing"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

func TestUlduzInitialHTMLShowsProductsBeforeCampaign(t *testing.T) {
	view := ssrView{Kind: "home", Template: "ulduz-gallery", Name: "اولدوز گالری", Banner: &shop.PromoBanner{Image: "/assets/images/ulduz-campaign.jpg", Href: "/shop", Alt: "کالکشن"}, Cards: []ssrCard{{Name: "لباس تازه", Image: "/assets/sample.jpg", URL: "/products/sample", Price: "۶۸۵٬۰۰۰", Available: true}}, Tiles: []ssrTile{{Name: "تیشرت", URL: "/shop?category=tee", Image: "/assets/category.jpg"}}}
	var body bytes.Buffer
	if err := publicSSRTemplate.Execute(&body, view); err != nil {
		t.Fatal(err)
	}
	html := body.String()
	product, campaign := strings.Index(html, `class="product-card`), strings.Index(html, `class="ulduz-promo"`)
	if product < 0 || campaign < product {
		t.Fatal("campaign must follow visible, server-rendered products")
	}
	if !strings.Contains(html, `loading="eager" fetchpriority="high"`) || !strings.Contains(html, "۶۸۵٬۰۰۰") {
		t.Fatal("first product must contain its image and price in initial HTML")
	}
	if strings.Contains(html, `class="categories"`) {
		t.Fatal("large category artwork must not precede the products")
	}
}
