package bootstrap

import (
	"encoding/json"
	"testing"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

func TestBanimodeFixtureCatalog(t *testing.T) {
	var products []shop.Product
	if err := json.Unmarshal(banimodeCatalog, &products); err != nil {
		t.Fatal(err)
	}
	if len(products) < 25 {
		t.Fatalf("catalog has only %d products", len(products))
	}
	ids, slugs, variants := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, p := range products {
		if err := p.Validate(); err != nil {
			t.Fatalf("%s: %v", p.ID, err)
		}
		if ids[p.ID] || slugs[p.Slug] {
			t.Fatalf("duplicate product %s / %s", p.ID, p.Slug)
		}
		ids[p.ID], slugs[p.Slug] = true, true
		for _, v := range p.Variants {
			if variants[v.ID] || v.Stock < 1 {
				t.Fatalf("invalid fixture variant %s", v.ID)
			}
			variants[v.ID] = true
		}
	}
}
