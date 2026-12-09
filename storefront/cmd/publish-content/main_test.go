package main

import (
	"encoding/json"
	"github.com/PouryDev/storefront/internal/domain/shop"
	"os"
	"testing"
)

func TestReviewedIliywContentBundle(t *testing.T) {
	raw, err := os.ReadFile("../../content/iliywstore.json")
	if err != nil {
		t.Fatal(err)
	}
	var b bundle
	if err = json.Unmarshal(raw, &b); err != nil {
		t.Fatal(err)
	}
	if len(b.Articles) != 6 || b.ReturnPolicy.Mode != "exceptions" {
		t.Fatal("content incomplete")
	}
	for _, a := range b.Articles {
		if err = a.Validate(); err != nil {
			t.Fatal(a.Slug, err)
		}
	}
	if err = (shop.Settings{ContentPages: b.Pages, SocialLinks: b.SocialLinks, EnamadHTML: b.EnamadHTML, ReturnPolicy: b.ReturnPolicy}).Validate(); err != nil {
		t.Fatal(err)
	}
}
