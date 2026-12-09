package shop

import (
	"encoding/json"
	"errors"
	"testing"
)

func attributeProduct() Product {
	return Product{ID: "p", Slug: "p", Name: "تابلو", Attributes: []ProductAttribute{{ID: "design", Name: "طرح", Options: []AttributeOption{{ID: "rose", Value: "گل"}, {ID: "sea", Value: "دریا"}}}, {ID: "material", Name: "جنس", Options: []AttributeOption{{ID: "wood", Value: "چوب"}}}}, Variants: []Variant{{ID: "rose-wood", Price: 10000, Stock: 3, Attributes: map[string]string{"design": "rose", "material": "wood"}}, {ID: "sea-wood", Price: 20000, Stock: 0, Attributes: map[string]string{"design": "sea", "material": "wood"}}}}
}
func TestDynamicAttributesValidateCombinationsAndDeriveOrderLabels(t *testing.T) {
	p := attributeProduct()
	p.NormalizeVariantLabels()
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	if p.Variants[0].Name != "طرح: گل / جنس: چوب" {
		t.Fatal(p.Variants[0].Name)
	}
	p.Attributes[0].Options[0].Value = "گل رز"
	p.NormalizeVariantLabels()
	if p.Variants[0].ID != "rose-wood" || p.Variants[0].Stock != 3 || p.Variants[0].Price != 10000 || p.Variants[0].Name != "طرح: گل رز / جنس: چوب" {
		t.Fatal("label edits changed inventory identity")
	}
	for name, change := range map[string]func(*Product){"duplicate combo": func(p *Product) { p.Variants[1].Attributes = p.Variants[0].Attributes }, "missing": func(p *Product) { delete(p.Variants[0].Attributes, "material") }, "extra": func(p *Product) { p.Variants[0].Attributes["model"] = "new" }, "unknown": func(p *Product) { p.Variants[0].Attributes["design"] = "missing" }, "duplicate Persian option": func(p *Product) {
		p.Attributes[0].Options[0].Value = "كاج"
		p.Attributes[0].Options[1].Value = "کاج"
	}, "duplicate name": func(p *Product) { p.Attributes[1].Name = "طرح" }, "unsafe id": func(p *Product) { p.Attributes[0].ID = "<x>" }} {
		t.Run(name, func(t *testing.T) {
			source, _ := json.Marshal(attributeProduct())
			var copy Product
			_ = json.Unmarshal(source, &copy)
			change(&copy)
			if err := copy.Validate(); !errors.Is(err, ErrInvalid) {
				t.Fatal(err)
			}
		})
	}
	legacy := Product{ID: "old", Slug: "old", Name: "قدیمی", Variants: []Variant{{ID: "v", Name: "M / مشکی", Size: "M", Price: 10000, Stock: 1}}}
	if err := legacy.Validate(); err != nil || legacy.VariantLabel(legacy.Variants[0]) != "M / مشکی" {
		t.Fatal(err)
	}
}
