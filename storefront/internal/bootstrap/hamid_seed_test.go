package bootstrap

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

func TestHamidFixtureIsWomenOnlyWithValidAssetsAndCollections(t *testing.T) {
	var products []shop.Product
	if err := json.Unmarshal(hamidCatalog, &products); err != nil {
		t.Fatal(err)
	}
	if len(products) != 12 {
		t.Fatalf("expected 12 sample products, got %d", len(products))
	}
	checkAsset := func(url string) {
		t.Helper()
		if !strings.HasPrefix(url, "/assets/") {
			t.Fatalf("fixture asset must be local: %s", url)
		}
		if _, err := os.Stat(filepath.Join("..", "adapter", "web", strings.TrimPrefix(url, "/"))); err != nil {
			t.Fatal(err)
		}
	}
	identities := map[string]bool{}
	for _, p := range products {
		if err := p.Validate(); err != nil {
			t.Fatalf("%s: %v", p.ID, err)
		}
		if !strings.Contains(p.Category, "زنانه") || !strings.Contains(p.Name, "زنانه") {
			t.Fatalf("non-womenswear product: %s", p.ID)
		}
		for _, id := range []string{"product:" + p.ID, "slug:" + p.Slug} {
			if identities[id] {
				t.Fatalf("duplicate identity: %s", id)
			}
			identities[id] = true
		}
		for _, image := range p.Images {
			checkAsset(image)
		}
		for _, v := range p.Variants {
			if identities[v.ID] {
				t.Fatalf("duplicate variant: %s", v.ID)
			}
			identities[v.ID] = true
		}
	}
	settings := shop.Settings{}
	initializeHamidSettings(&settings)
	if err := settings.Validate(); err != nil {
		t.Fatal(err)
	}
	checkAsset(settings.Logo)
	for _, banner := range settings.Banners {
		checkAsset(banner.Image)
		checkAsset(banner.MobileImage)
	}
	for _, collection := range settings.Collections {
		if err := collection.Validate(); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, product := range products {
			found = found || collection.Matches(product)
		}
		if !found {
			t.Fatalf("collection has no matching product: %s", collection.Slug)
		}
	}
}
