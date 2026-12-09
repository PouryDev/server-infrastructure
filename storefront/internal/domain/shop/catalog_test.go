package shop

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAutomaticCollectionRulesNormalizePersianAndAlwaysRequireStock(t *testing.T) {
	c := Collection{Mode: "automatic", Rule: CollectionRule{Categories: []string{"  كفش‌ زنانه "}, Tags: []string{"تخفیف", "تابستان"}, Match: "all"}}
	p := Product{ID: "shoe", Active: true, Category: "کفش زنانه", Tags: []string{"تخفیف", "تابستان"}, Variants: []Variant{{Stock: 1}}}
	if !c.Matches(p) {
		t.Fatal("normalized all rule did not match")
	}
	p.Tags = []string{"تخفیف"}
	if c.Matches(p) {
		t.Fatal("all rule accepted a missing tag")
	}
	c.Rule.Match = "any"
	if !c.Matches(p) {
		t.Fatal("any rule did not match category")
	}
	p.Variants[0].Stock = 0
	if c.Matches(p) {
		t.Fatal("category OR tag bypassed stock requirement")
	}
	p.Variants[0].Stock = 1
	p.Active = false
	if c.Matches(p) {
		t.Fatal("automatic collection exposed an inactive product")
	}
}

func TestCollectionRulesRejectMalformedOrUnboundedInput(t *testing.T) {
	for _, c := range []Collection{
		{Mode: "sql"},
		{Mode: "automatic"},
		{Mode: "automatic", Rule: CollectionRule{Tags: []string{"sale"}, Match: "sql"}},
		{Mode: "automatic", Rule: CollectionRule{Tags: []string{"sale"}}, ProductIDs: []string{"manual"}},
		{Mode: "automatic", Rule: CollectionRule{Tags: []string{strings.Repeat("x", 201)}}},
		{Mode: "automatic", Rule: CollectionRule{Tags: []string{"\n"}}},
		{Mode: "automatic", Rule: CollectionRule{Tags: make([]string, 51)}},
	} {
		if c.ValidateRule() == nil {
			t.Fatalf("invalid rule accepted: %+v", c)
		}
	}
	var c Collection
	if json.Unmarshal([]byte(`{"rule":{"tags":"sale"}}`), &c) == nil {
		t.Fatal("invalid JSON rule shape accepted")
	}
	manual := Collection{ProductIDs: []string{"shoe"}}
	if !manual.Matches(Product{ID: "shoe", Active: true}) {
		t.Fatal("legacy manual selection must retain sold-out products")
	}
}
