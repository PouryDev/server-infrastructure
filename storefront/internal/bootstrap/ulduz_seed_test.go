package bootstrap

import (
	"encoding/json"
	"testing"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

func TestUlduzCatalogHasValidProductsAndReachableCollections(t *testing.T) {
	var products []shop.Product
	if err := json.Unmarshal(ulduzCatalog, &products); err != nil {
		t.Fatal(err)
	}
	if len(products) != 12 {
		t.Fatalf("expected 12 sample products; got %d", len(products))
	}
	ids, slugs, variants := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, p := range products {
		if err := p.Validate(); err != nil {
			t.Fatalf("%s: %v", p.ID, err)
		}
		if ids[p.ID] || slugs[p.Slug] {
			t.Fatalf("duplicate product identity: %s", p.ID)
		}
		ids[p.ID], slugs[p.Slug] = true, true
		for _, v := range p.Variants {
			if variants[v.ID] {
				t.Fatalf("duplicate variant identity: %s", v.ID)
			}
			variants[v.ID] = true
		}
	}
	settings := shop.Settings{}
	initializeUlduzSettings(&settings)
	if err := settings.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, c := range settings.Collections {
		if err := c.Validate(); err != nil {
			t.Fatalf("%s: %v", c.Slug, err)
		}
		found := false
		for _, p := range products {
			found = found || c.Matches(p)
		}
		if !found {
			t.Fatalf("collection %s has no reachable products", c.Slug)
		}
	}
}
