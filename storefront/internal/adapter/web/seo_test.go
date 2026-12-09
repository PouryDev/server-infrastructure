package web

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/PouryDev/storefront/internal/usecase/commerce"
	"html/template"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type editorialFixture struct {
	commerce.Repository
	countErr      error
	offset, limit int
	article       shop.Article
}

func (f *editorialFixture) Settings(context.Context, bool) (shop.Settings, error) {
	return shop.Settings{Name: "فروشگاه نمونه", Modules: map[string]bool{"collections": true}}, nil
}
func (f *editorialFixture) Articles(context.Context) ([]shop.Article, error) {
	return []shop.Article{f.article}, nil
}
func (f *editorialFixture) Article(_ context.Context, slug string) (shop.Article, error) {
	if slug != f.article.Slug {
		return shop.Article{}, shop.ErrNotFound
	}
	return f.article, nil
}
func (f *editorialFixture) SEOCounts(context.Context) (shop.SEOCounts, error) {
	return shop.SEOCounts{Products: 5001, Articles: 1}, f.countErr
}
func (f *editorialFixture) SEOItems(_ context.Context, kind string, offset, limit int) ([]shop.SEOItem, error) {
	f.offset, f.limit = offset, limit
	return []shop.SEOItem{{Slug: "quoted-&-item", Image: "/media/image", ModifiedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}}, nil
}
func editorialServer(f *editorialFixture) *Server {
	return New(Server{Origin: fixtureOrigin, App: commerce.New(f, nil, fixtureOrigin), Catalog: &ssrCatalogFixture{}})
}
func TestSitemapIndexSplitsProductsAndUsesConfiguredOrigin(t *testing.T) {
	f := &editorialFixture{}
	s := editorialServer(f)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), "GET", fixtureOrigin+"/sitemap.xml", nil))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var index struct {
		Maps []struct {
			Loc string `xml:"loc"`
		} `xml:"sitemap"`
	}
	if err := xml.Unmarshal(w.Body.Bytes(), &index); err != nil {
		t.Fatal(err)
	}
	if len(index.Maps) != 4 || index.Maps[2].Loc != fixtureOrigin+"/sitemaps/products-2.xml" {
		t.Fatal(index)
	}
	w = httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), "GET", fixtureOrigin+"/sitemaps/products-2.xml", nil))
	if w.Code != 200 || f.offset != 5000 || f.limit != 5000 {
		t.Fatal(w.Code, f.offset, f.limit)
	}
	if !strings.Contains(w.Body.String(), "&amp;") || !strings.Contains(w.Body.String(), "2026-01-02T03:04:05Z") {
		t.Fatal(w.Body.String())
	}
	var set struct {
		URLs []struct {
			Loc string `xml:"loc"`
		} `xml:"url"`
	}
	if err := xml.Unmarshal(w.Body.Bytes(), &set); err != nil || len(set.URLs) != 1 {
		t.Fatal(err, w.Body.String())
	}
	for _, path := range []string{"/sitemaps/products-3.xml", "/sitemaps/products-0.xml", "/sitemaps/private-1.xml"} {
		w = httptest.NewRecorder()
		s.Handler().ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), "GET", fixtureOrigin+path, nil))
		if w.Code != 404 {
			t.Fatal(path, w.Code)
		}
	}
}
func TestSitemapFailureIsRetryableAndRobotsAdvertisesIndex(t *testing.T) {
	f := &editorialFixture{countErr: errors.New("database unavailable")}
	s := editorialServer(f)
	for _, path := range []string{"/sitemap.xml", "/sitemaps/products-1.xml"} {
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), "GET", fixtureOrigin+path, nil))
		if w.Code != 503 {
			t.Fatal(w.Code)
		}
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), "GET", fixtureOrigin+"/robots.txt", nil))
	if !strings.Contains(w.Body.String(), "Sitemap: "+fixtureOrigin+"/sitemap.xml") || !strings.Contains(w.Body.String(), "Disallow: /api/") {
		t.Fatal(w.Body.String())
	}
}
func TestProductMetadataMatchesPublicDiscountsAndEscapesMerchantText(t *testing.T) {
	s := &Server{Origin: "https://store.example"}
	p := shop.Product{ID: "p", Slug: "p", Name: "تابلو </script><script>bad</script>", Image: "/media/p", Variants: []shop.Variant{{ID: "v1", Stock: 2, Price: 100000}, {ID: "v2", Stock: 0, Price: 1000}, {ID: "v3", Stock: 1, Price: 200000}}}
	raw, _ := json.Marshal(ssrBootstrap{Product: &p})
	settings := shop.Settings{Name: "ایلی", Modules: map[string]bool{"discounts": true}, Promotions: []shop.CatalogPromotion{{Kind: "percent", Value: 10, StartsAt: time.Now().Add(-time.Hour)}}}
	m := s.metadata(httptest.NewRequest("GET", "https://store.example/products/p?color=red&utm_source=instagram", nil), settings, templateJS(raw))
	if m.Canonical != "https://store.example/products/p" || strings.Contains(string(m.JSONLD), "</script>") {
		t.Fatal(m)
	}
	var graph struct {
		Graph []map[string]any `json:"@graph"`
	}
	if err := json.Unmarshal([]byte(m.JSONLD), &graph); err != nil {
		t.Fatal(err)
	}
	offer := graph.Graph[1]["offers"].(map[string]any)
	if offer["lowPrice"] != "90000" || offer["highPrice"] != "180000" || offer["priceCurrency"] != "IRR" {
		t.Fatal(offer)
	}
}
func templateJS(b []byte) template.JS { return template.JS(b) }
func TestMerchantArticleIsRenderedInHTMLAndUnknownArticleIs404(t *testing.T) {
	now := time.Now().Add(-time.Hour)
	f := &editorialFixture{article: shop.Article{ID: "a", Slug: "wall-guide", Title: "راهنمای انتخاب تابلو", Excerpt: "چطور تابلو را انتخاب کنیم", Author: "تیم فروشگاه", Published: true, PublishedAt: now, ModifiedAt: now, Sections: []shop.ArticleSection{{Heading: "اندازه دیوار", Paragraphs: []string{"دیوار را اندازه بگیرید."}}}, Links: []shop.ContentLink{{Label: "مدل‌های تابلو", URL: "/category/boards"}}}}
	s := editorialServer(f)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), "GET", fixtureOrigin+"/blog/wall-guide", nil))
	body := w.Body.String()
	if w.Code != 200 || !strings.Contains(body, "<h2>اندازه دیوار</h2>") || !strings.Contains(body, `href="/category/boards"`) || !strings.Contains(body, "BlogPosting") {
		t.Fatal(w.Code, body)
	}
	w = httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), "GET", fixtureOrigin+"/blog/missing", nil))
	if w.Code != 404 || w.Header().Get("X-Robots-Tag") != "noindex, nofollow" {
		t.Fatal(w.Code, w.Header())
	}
	for _, path := range []string{"/account", "/checkout", "/search?q=تابلو", "/shop?sort=newest"} {
		m := s.metadata(httptest.NewRequest("GET", fixtureOrigin+path, nil), shop.Settings{Name: "فروشگاه"}, "")
		if !strings.HasPrefix(m.Robots, "noindex") {
			t.Fatal(path, m.Robots)
		}
	}
}
