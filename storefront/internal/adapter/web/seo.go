package web

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"github.com/PouryDev/storefront/internal/domain/shop"
	"html/template"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const sitemapSize = 5000

type pageMetadata struct {
	Title, Description, Canonical, Robots, Image, Type string
	JSONLD                                             template.JS
}

func shortText(value string, n int) string {
	value = strings.Join(strings.Fields(value), " ")
	if utf8.RuneCountInString(value) > n {
		return string([]rune(value)[:n-1]) + "…"
	}
	return value
}
func (s *Server) metadata(r *http.Request, settings shop.Settings, raw template.JS) pageMetadata {
	var boot ssrBootstrap
	_ = json.Unmarshal([]byte(raw), &boot)
	origin := strings.TrimSuffix(s.Origin, "/")
	path := r.URL.Path
	canonicalPath := path
	m := pageMetadata{Title: settings.Name + " | خرید آنلاین محصولات", Description: shortText(settings.Description, 160), Canonical: origin + path, Robots: "index, follow", Type: "website"}
	if m.Description == "" {
		m.Description = "محصولات " + settings.Name + " را با تصاویر، مشخصات، قیمت و موجودی بررسی کنید و آنلاین سفارش دهید."
	}
	if settings.Logo != "" {
		m.Image = origin + settings.Logo
	}
	if boot.Config != nil {
		categoryName := r.URL.Query().Get("category")
		for _, c := range boot.Config.Taxonomy.Categories {
			if c.Active && (path == "/category/"+c.Slug || path == "/shop" && categoryName == c.Name) {
				m.Title = "خرید " + c.Name + " | " + settings.Name
				m.Description = shortText("مشاهده و خرید "+c.Name+" در "+settings.Name+"؛ تصاویر، مشخصات، قیمت و موجودی مدل‌های مختلف را بررسی کنید. "+c.Description, 160)
				if c.Slug != "" {
					canonicalPath = "/category/" + url.PathEscape(c.Slug)
				}
				break
			}
		}
		for _, c := range boot.Config.Collections {
			if path == "/collections/"+c.Collection.Slug {
				m.Title = c.Collection.Name + " | " + settings.Name
				m.Description = shortText(c.Collection.Description, 160)
				if c.Collection.Image != "" {
					m.Image = origin + c.Collection.Image
				}
			}
		}
	}
	switch path {
	case "/shop":
		if !r.URL.Query().Has("category") {
			m.Title = "همه محصولات | " + settings.Name
		}
		if brand := r.URL.Query().Get("brand"); brand != "" {
			m.Title = "خرید محصولات " + brand + " | " + settings.Name
			canonicalPath = "/shop?brand=" + url.QueryEscape(brand)
		}
	case "/categories":
		m.Title = "دسته‌بندی محصولات | " + settings.Name
		m.Description = "دسته‌بندی محصولات " + settings.Name + " را ببینید و مستقیم به مدل‌ها، قیمت‌ها و مشخصات کالاهای دلخواه برسید."
	case "/brands", "/manufacturers":
		m.Title = "برندهای فروشگاه | " + settings.Name
		canonicalPath = "/brands"
	case "/collections/all":
		m.Title = "کالکشن‌ها | " + settings.Name
		if settings.Theme.Template == "hamid-diamond" {
			m.Title = "کلکسیون‌ها | " + settings.Name
		}
	case "/blog":
		m.Title = "مجله و راهنمای خرید | " + settings.Name
		m.Description = "راهنمای انتخاب، خرید و نگهداری محصولات " + settings.Name + "؛ نکته‌های کاربردی برای انتخاب آگاهانه و مقایسه مدل‌ها."
	case "/flashsales":
		m.Title = "پیشنهادهای ویژه | " + settings.Name
	case "/outlet":
		m.Title = "محصولات تخفیف‌دار | " + settings.Name
	}
	if strings.HasPrefix(path, "/pages/") {
		if p, ok := settings.ContentPages[strings.TrimPrefix(path, "/pages/")]; ok {
			m.Title = p.Title + " | " + settings.Name
			m.Description = shortText(p.Body, 160)
		}
	}
	graph := []any{map[string]any{"@type": "Organization", "@id": origin + "/#store", "name": settings.Name, "url": origin + "/"}}
	if path == "/" {
		graph = append(graph, map[string]any{"@type": "WebSite", "@id": origin + "/#website", "url": origin + "/", "name": settings.Name, "inLanguage": "fa-IR"})
	}
	if p := boot.Product; p != nil {
		m.Title = p.Name + " | " + settings.Name
		m.Description = shortText(p.Description, 160)
		if m.Description == "" {
			m.Description = "خرید " + p.Name + " از " + settings.Name + "؛ تصاویر، مشخصات، مدل‌های موجود و قیمت را قبل از ثبت سفارش بررسی کنید."
		}
		if p.Image != "" {
			m.Image = origin + p.Image
		}
		m.Type = "product"
		product := map[string]any{"@type": "Product", "@id": origin + path + "#product", "name": p.Name, "description": m.Description, "image": []string{m.Image}, "url": origin + path}
		if p.Image == "" {
			delete(product, "image")
		}
		if p.Brand != "" {
			product["brand"] = map[string]string{"@type": "Brand", "name": p.Brand}
		}
		low, high, available := int64(0), int64(0), false
		for _, v := range p.Variants {
			if v.Stock > 0 {
				available = true
			}
		}
		count := 0
		for _, v := range p.Variants {
			if available && v.Stock <= 0 {
				continue
			}
			price := publicVariantPrice(*p, v, settings)
			if count == 0 || price < low {
				low = price
			}
			if price > high {
				high = price
			}
			count++
		}
		if count > 0 {
			availability := "https://schema.org/OutOfStock"
			if available {
				availability = "https://schema.org/InStock"
			}
			product["offers"] = map[string]any{"@type": "AggregateOffer", "priceCurrency": "IRR", "lowPrice": strconv.FormatInt(low, 10), "highPrice": strconv.FormatInt(high, 10), "offerCount": count, "availability": availability, "url": origin + path, "seller": map[string]string{"@id": origin + "/#store"}}
		}
		graph = append(graph, product)
	}
	if a := boot.Article; a != nil {
		m.Title = a.Title + " | " + settings.Name
		m.Description = shortText(a.Excerpt, 160)
		m.Type = "article"
		if a.Image != "" {
			m.Image = origin + a.Image
		}
		graph = append(graph, map[string]any{"@type": "BlogPosting", "@id": origin + path + "#article", "headline": a.Title, "description": a.Excerpt, "image": []string{m.Image}, "datePublished": a.PublishedAt.Format(time.RFC3339), "dateModified": a.ModifiedAt.Format(time.RFC3339), "author": map[string]string{"@type": "Organization", "name": a.Author, "url": origin + "/pages/about"}, "publisher": map[string]string{"@id": origin + "/#store"}, "mainEntityOfPage": origin + path, "inLanguage": "fa-IR"})
	}
	private := slices.Contains([]string{"/login", "/order", "/cart", "/checkout", "/payment/result"}, path) || strings.HasPrefix(path, "/account") || strings.HasPrefix(path, "/seller") || strings.HasPrefix(path, "/admin") || strings.HasPrefix(path, "/demo-payment/")
	if private || boot.Status >= 400 {
		m.Robots = "noindex, nofollow"
	} else {
		q := r.URL.Query()
		for _, key := range []string{"q", "size", "color", "min", "max", "sort", "stock", "available", "cursor", "page", "tag", "discounted"} {
			if q.Has(key) {
				m.Robots = "noindex, follow"
			}
		}
		if path == "/search" {
			m.Robots = "noindex, follow"
		}
	}
	m.Canonical = origin + canonicalPath
	graph = append(graph, map[string]any{"@type": "BreadcrumbList", "itemListElement": []any{map[string]any{"@type": "ListItem", "position": 1, "name": settings.Name, "item": origin + "/"}, map[string]any{"@type": "ListItem", "position": 2, "name": strings.Split(m.Title, " | ")[0], "item": m.Canonical}}})
	encoded, _ := json.Marshal(map[string]any{"@context": "https://schema.org", "@graph": graph})
	m.JSONLD = template.JS(encoded)
	return m
}
func publicVariantPrice(p shop.Product, v shop.Variant, settings shop.Settings) int64 {
	discount := int64(0)
	if !settings.Modules["discounts"] {
		return v.Price
	}
	now := time.Now()
	for _, d := range settings.Promotions {
		if now.Before(d.StartsAt) || !d.EndsAt.IsZero() && !now.Before(d.EndsAt) || len(d.Products) > 0 && !slices.Contains(d.Products, p.ID) || len(d.Variants) > 0 && !slices.Contains(d.Variants, v.ID) {
			continue
		}
		if len(d.Categories) > 0 {
			matched := false
			names := append(slices.Clone(p.CategoryPath), p.Category)
			for _, c := range d.Categories {
				for _, n := range names {
					if strings.EqualFold(strings.TrimSpace(c), strings.TrimSpace(n)) {
						matched = true
					}
				}
			}
			if !matched {
				continue
			}
		}
		amount := d.Value
		if d.Kind == "percent" {
			amount = v.Price * d.Value / 100
		} else if d.Kind != "fixed" {
			continue
		}
		if d.Cap > 0 && amount > d.Cap {
			amount = d.Cap
		}
		if amount > discount {
			discount = amount
		}
	}
	if discount > v.Price {
		discount = v.Price
	}
	return v.Price - discount
}

type sitemapURL struct {
	Loc     string        `xml:"loc"`
	Lastmod string        `xml:"lastmod,omitempty"`
	Image   *sitemapImage `xml:"image:image,omitempty"`
}
type sitemapImage struct {
	Loc string `xml:"image:loc"`
}
type sitemapSet struct {
	XMLName xml.Name     `xml:"urlset"`
	XMLNS   string       `xml:"xmlns,attr"`
	Images  string       `xml:"xmlns:image,attr"`
	URLs    []sitemapURL `xml:"url"`
}
type sitemapIndex struct {
	XMLName xml.Name     `xml:"sitemapindex"`
	XMLNS   string       `xml:"xmlns,attr"`
	Maps    []sitemapURL `xml:"sitemap"`
}

func sitemapWrite(w http.ResponseWriter, data any) {
	raw, e := xml.Marshal(data)
	if e != nil {
		http.Error(w, "Sitemap unavailable", 503)
		return
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write([]byte(xml.Header))
	_, _ = w.Write(raw)
}
func (s *Server) seoRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /robots.txt", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = fmt.Fprintf(w, "User-agent: *\nAllow: /\nDisallow: /api/\nDisallow: /seller\nDisallow: /admin\nDisallow: /payment/\nDisallow: /demo-payment/\n\nSitemap: %s/sitemap.xml\n", s.Origin)
	})
	m.HandleFunc("GET /sitemap.xml", func(w http.ResponseWriter, r *http.Request) {
		n := shop.SEOCounts{}
		var e error
		if s.App != nil {
			n, e = s.App.SEOCounts(r.Context())
		}
		if e != nil {
			http.Error(w, "Sitemap unavailable", 503)
			return
		}
		index := sitemapIndex{XMLNS: "http://www.sitemaps.org/schemas/sitemap/0.9", Maps: []sitemapURL{{Loc: s.Origin + "/sitemaps/pages.xml"}}}
		for _, kind := range []struct {
			Name  string
			Count int
		}{{"products", n.Products}, {"articles", n.Articles}} {
			for page := 1; page <= (kind.Count+sitemapSize-1)/sitemapSize; page++ {
				index.Maps = append(index.Maps, sitemapURL{Loc: fmt.Sprintf("%s/sitemaps/%s-%d.xml", s.Origin, kind.Name, page)})
			}
		}
		sitemapWrite(w, index)
	})
	m.HandleFunc("GET /sitemaps/{file}", s.sitemapPart)
	m.HandleFunc("GET /api/articles", func(w http.ResponseWriter, r *http.Request) {
		items, e := s.App.Articles(r.Context())
		if e != nil {
			failure(w, e)
			return
		}
		jsonOut(w, 200, items)
	})
	m.HandleFunc("GET /api/articles/{slug}", func(w http.ResponseWriter, r *http.Request) {
		item, e := s.App.Article(r.Context(), r.PathValue("slug"))
		if e != nil {
			failure(w, e)
			return
		}
		jsonOut(w, 200, item)
	})
}
func (s *Server) sitemapPart(w http.ResponseWriter, r *http.Request) {
	set := sitemapSet{XMLNS: "http://www.sitemaps.org/schemas/sitemap/0.9", Images: "http://www.google.com/schemas/sitemap-image/1.1", URLs: []sitemapURL{}}
	add := func(path string) { set.URLs = append(set.URLs, sitemapURL{Loc: s.Origin + path}) }
	file := r.PathValue("file")
	if file == "pages.xml" {
		for _, path := range []string{"/", "/shop", "/categories", "/brands", "/collections/all", "/blog"} {
			add(path)
		}
		settings := shop.Settings{}
		var err error
		if s.Catalog != nil {
			settings, err = s.Catalog.Config(r.Context())
		} else if s.App != nil {
			settings, err = s.App.Settings(r.Context())
		}
		if err != nil {
			http.Error(w, "Sitemap unavailable", 503)
			return
		}
		for _, slug := range []string{"about", "contact", "terms", "returns", "shopping-guide", "faq"} {
			add("/pages/" + slug)
		}
		for slug := range settings.ContentPages {
			if !slices.Contains([]string{"about", "contact", "terms", "returns", "shopping-guide", "faq"}, slug) {
				add("/pages/" + url.PathEscape(slug))
			}
		}
		if s.Catalog != nil {
			taxonomy, e := s.Catalog.Taxonomy(r.Context())
			if e != nil {
				http.Error(w, "Sitemap unavailable", 503)
				return
			}
			for _, c := range taxonomy.Categories {
				if c.Active && c.Slug != "" {
					add("/category/" + url.PathEscape(c.Slug))
				}
			}
			for _, b := range taxonomy.Brands {
				if !b.Active {
					continue
				}
				add("/shop?brand=" + url.QueryEscape(b.Name))
			}
			collections, e := s.Catalog.Collections(r.Context())
			if e != nil {
				http.Error(w, "Sitemap unavailable", 503)
				return
			}
			for _, c := range collections {
				if settings.Modules["collections"] && c.Collection.Active {
					add("/collections/" + url.PathEscape(c.Collection.Slug))
				}
			}
		}
		sitemapWrite(w, set)
		return
	}
	kind, part, ok := strings.Cut(strings.TrimSuffix(file, ".xml"), "-")
	page, e := strconv.Atoi(part)
	if !ok || !strings.HasSuffix(file, ".xml") || e != nil || page < 1 || page > 100000 || kind != "products" && kind != "articles" || s.App == nil {
		http.NotFound(w, r)
		return
	}
	n, e := s.App.SEOCounts(r.Context())
	if e != nil {
		http.Error(w, "Sitemap unavailable", 503)
		return
	}
	count := n.Products
	if kind == "articles" {
		count = n.Articles
	}
	if (page-1)*sitemapSize >= count {
		http.NotFound(w, r)
		return
	}
	items, e := s.App.SEOItems(r.Context(), kind, (page-1)*sitemapSize, sitemapSize)
	if e != nil {
		if errors.Is(e, shop.ErrNotFound) {
			http.NotFound(w, r)
		} else {
			http.Error(w, "Sitemap unavailable", 503)
		}
		return
	}
	for _, item := range items {
		path := "/products/"
		if kind == "articles" {
			path = "/blog/"
		}
		entry := sitemapURL{Loc: s.Origin + path + url.PathEscape(item.Slug)}
		if !item.ModifiedAt.IsZero() && !item.ModifiedAt.After(time.Now()) {
			entry.Lastmod = item.ModifiedAt.Format(time.RFC3339)
		}
		if item.Image != "" && shop.LocalImage(item.Image) {
			entry.Image = &sitemapImage{Loc: s.Origin + item.Image}
		}
		set.URLs = append(set.URLs, entry)
	}
	sitemapWrite(w, set)
}
