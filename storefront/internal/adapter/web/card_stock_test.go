package web

import (
	"bytes"
	"strings"
	"testing"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

func TestInitialCatalogHTMLCommunicatesStockBeforeHydration(t *testing.T) {
	for _, templateName := range []string{"", "jemeh-shop"} {
		for _, tc := range []struct {
			name      string
			variants  []shop.Variant
			available bool
		}{
			{"sold out", []shop.Variant{{Price: 100000, Stock: 0, OldPrice: 200000}}, false},
			{"no variants", nil, false},
			{"one combination available", []shop.Variant{{Price: 100000, Stock: 0}, {Price: 200000, Stock: 2}}, true},
		} {
			var out bytes.Buffer
			view := ssrView{Kind: "catalog", Template: templateName, Cards: ssrCards([]shop.ProductCard{{Name: "محصول", Slug: "sample", Active: true, Variants: tc.variants}})}
			if err := publicSSRTemplate.Execute(&out, view); err != nil {
				t.Fatal(err)
			}
			html := out.String()
			if strings.Contains(html, `class="price"`) != tc.available || strings.Contains(html, "is-unavailable") == tc.available {
				t.Fatalf("%s/%s: inconsistent stock UI: %s", templateName, tc.name, html)
			}
			if !tc.available && (!strings.Contains(html, "فعلاً ناموجود") || !strings.Contains(html, "card-stock-badge") || strings.Contains(html, "تومان")) {
				t.Fatalf("%s/%s: sold-out card advertises a price: %s", templateName, tc.name, html)
			}
			if !strings.Contains(html, `href="/products/sample"`) {
				t.Fatal("sold-out details must remain browsable")
			}
		}
	}
}
