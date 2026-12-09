package shop

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestProductBrandExplicitNullAndLegacyLabel(t *testing.T) {
	for _, c := range []struct {
		body     string
		explicit bool
		id       string
	}{{`{"brand":"Legacy"}`, false, ""}, {`{"brand":"Stale display","brandId":null}`, true, ""}, {`{"brandId":"brand-id"}`, true, "brand-id"}} {
		var product Product
		if err := json.Unmarshal([]byte(c.body), &product); err != nil {
			t.Fatal(err)
		}
		if product.BrandIDExplicit != c.explicit || c.id != "" && (product.BrandID == nil || *product.BrandID != c.id) {
			t.Fatalf("brand identity mismatch: %+v", product)
		}
		raw, err := json.Marshal(product)
		if err != nil {
			t.Fatal(err)
		}
		if c.explicit && !strings.Contains(string(raw), `"brandId":`) {
			t.Fatal("explicit nullable brand omitted")
		}
	}
	raw, err := json.Marshal(Product{})
	if err != nil || !strings.Contains(string(raw), `"brandId":null`) {
		t.Fatal("unbranded product must expose nullable brandId")
	}
}

func TestManagedTaxonomyValidatesIdentityAndImages(t *testing.T) {
	c := Category{ID: "cat", Name: "لباس", Slug: "clothing", Active: true}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	c.ParentID = &c.ID
	if c.Validate() == nil {
		t.Fatal("self-parent accepted")
	}
	c.ParentID = nil
	c.Image = "https://outside.invalid/image.png"
	if c.Validate() == nil {
		t.Fatal("external taxonomy image accepted")
	}
	b := Brand{ID: "brand", Name: "برند", Slug: "brand", Logo: "/assets/logo.svg"}
	if err := b.Validate(); err != nil {
		t.Fatal(err)
	}
	b.Name = "\n"
	if b.Validate() == nil {
		t.Fatal("blank brand accepted")
	}
	for _, name := range []string{"\u200c", "\u200b\u200d\ufeff", "...", "   "} {
		b.Name = name
		c.Name, c.Image = name, ""
		if b.Validate() == nil || c.Validate() == nil {
			t.Fatalf("invisible/nonmeaningful taxonomy name accepted: %q", name)
		}
	}
}

func TestAutomaticParentCategoryRuleUsesPathAndRequiresStock(t *testing.T) {
	p := Product{ID: "child", Category: "پیراهن", CategoryPath: []string{"پوشاک", "پیراهن"}, Active: true, Variants: []Variant{{Stock: 1}}}
	c := Collection{Mode: "automatic", Rule: CollectionRule{Categories: []string{"پوشاک"}, Match: "all"}}
	if !c.Matches(p) {
		t.Fatal("parent category rule excluded child product")
	}
	p.Variants[0].Stock = 0
	if c.Matches(p) {
		t.Fatal("parent category rule included unavailable child product")
	}
}
