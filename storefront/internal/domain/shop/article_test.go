package shop

import (
	"testing"
	"time"
)

func TestArticleRejectsUnsafeDestinationsAndInvalidPublishingDates(t *testing.T) {
	now := time.Now()
	a := Article{ID: "article", Slug: "guide", Title: "راهنما", PublishedAt: now, ModifiedAt: now, Sections: []ArticleSection{{Heading: "انتخاب", Paragraphs: []string{"راهنمای انتخاب"}}}, Links: []ContentLink{{Label: "محصولات", URL: "/shop"}}}
	if a.Validate() != nil {
		t.Fatal("valid article rejected")
	}
	for _, href := range []string{"javascript:alert(1)", "//evil.example/x", "https://evil.example"} {
		b := a
		b.Links = []ContentLink{{URL: href}}
		if b.Validate() == nil {
			t.Fatal(href)
		}
	}
	a.ModifiedAt = now.Add(-time.Hour)
	if a.Validate() == nil {
		t.Fatal("date regression accepted")
	}
}
