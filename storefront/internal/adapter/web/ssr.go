package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

type ssrProductKey struct{}

func withSSRProduct(r *http.Request, product shop.Product) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), ssrProductKey{}, product))
}

type ssrConfig struct {
	Settings    shop.Settings            `json:"settings"`
	Collections []shop.CollectionSummary `json:"collections"`
	Taxonomy    shop.Taxonomy            `json:"taxonomy"`
}
type ssrBootstrap struct {
	Status   int             `json:"status,omitempty"`
	Articles []shop.Article  `json:"articles,omitempty"`
	Article  *shop.Article   `json:"article,omitempty"`
	URL      string          `json:"url"`
	Config   *ssrConfig      `json:"config,omitempty"`
	Product  *shop.Product   `json:"product,omitempty"`
	Catalog  any             `json:"catalog,omitempty"`
	Home     *ssrHomeCatalog `json:"home,omitempty"`
}
type ssrHomeCatalog struct {
	Popular shop.CatalogPage  `json:"popular"`
	Newest  shop.CatalogPage  `json:"newest"`
	House   *shop.CatalogPage `json:"house,omitempty"`
}

// Hydrate the actual home rails in the HTML instead of loading a throwaway
// preview followed by another browser-to-origin round trip for the same page.
func (s *Server) homeCatalog(ctx context.Context, templateName string) (*ssrHomeCatalog, error) {
	home := &ssrHomeCatalog{}
	popular, newest := shop.CatalogQuery{Limit: 10, Sort: "popular"}, shop.CatalogQuery{Limit: 10, Sort: "newest"}
	if templateName == "jemeh-shop" || templateName == "ulduz-gallery" || templateName == "hamid-diamond" || templateName == "lenz-studio" {
		popular.Available = true
		newest.Available = true
		newest.Limit = 12
	}
	var err error
	if home.Popular, err = s.Catalog.Products(ctx, popular); err != nil {
		return nil, err
	}
	if home.Newest, err = s.Catalog.Products(ctx, newest); err != nil {
		return nil, err
	}
	if templateName != "jemeh-shop" && templateName != "ulduz-gallery" && templateName != "hamid-diamond" && templateName != "lenz-studio" {
		page, err := s.Catalog.Products(ctx, shop.CatalogQuery{Limit: 10, Category: "لوازم خانه"})
		if err != nil {
			return nil, err
		}
		home.House = &page
	}
	return home, nil
}

type ssrCard struct {
	Name, Brand, Image, URL, Price string
	Available                      bool
}
type ssrTile struct {
	Name, Image, URL, Description string
	Count                         int
}
type ssrView struct {
	Articles                                                                     []shop.Article
	Article                                                                      *shop.Article
	Kind, Name, Title, Message, Image, Price, Brand, Category, NextURL, Template string
	Banner                                                                       *shop.PromoBanner
	Inset                                                                        *shop.PromoBanner
	Cards                                                                        []ssrCard
	Tiles                                                                        []ssrTile
	Total                                                                        int
	Winner                                                                       *ssrCard
	TryOn                                                                        bool
}

var publicSSRTemplate = template.Must(template.New("public").Funcs(template.FuncMap{"image": ssrImage}).Parse(`
<div class="container ssr-content{{if and (eq .Kind "home") (eq .Template "ulduz-gallery")}} ulduz-home{{end}}" data-ssr-content>
{{if eq .Kind "home"}}{{if eq .Template "ulduz-gallery"}}<header class="ulduz-intro"><div><span class="ulduz-kicker" lang="en" dir="ltr">ULDUZ • WEAR YOUR MOOD</span><h1>یه استایل تازه، <em>شبیه خودت.</em></h1></div><span class="ulduz-sticker" aria-hidden="true">✦</span></header><nav class="ulduz-category-chips" aria-label="دسته‌بندی محصولات"><a class="selected" href="/shop?sort=new">همه تازه‌ها</a>{{range .Tiles}}<a href="{{.URL}}">{{.Name}}</a>{{end}}</nav>{{else if eq .Template "jemeh-shop"}}<h1 class="ssr-store-title" style="position:absolute;width:1px;height:1px;overflow:hidden;clip-path:inset(50%)">{{.Name}}</h1>{{if .Banner}}<div class="jemeh-hero-wrap"><div class="hero-slider"><a class="hero-slide" style="visibility:visible;position:relative" href="{{.Banner.Href}}"><picture><img src="{{image .Banner.Image}}" alt="{{.Banner.Alt}}" fetchpriority="high"></picture><span class="jemeh-slide-caption"><small lang="en" dir="ltr">THE JEMEH EDIT</small><strong>{{.Banner.Alt}}</strong><span>کشف این انتخاب ←</span></span></a></div></div>{{end}}{{else}}<h1 class="ssr-store-title" style="position:absolute;width:1px;height:1px;overflow:hidden;clip-path:inset(50%)">{{.Name}}</h1>{{if .Banner}}<div class="hero-layout"><div class="hero-slider"><a href="{{.Banner.Href}}"><picture>{{if .Banner.MobileImage}}<source media="(max-width:767px)" srcset="{{image .Banner.MobileImage}}">{{end}}<img src="{{image .Banner.Image}}" alt="{{.Banner.Alt}}" fetchpriority="high"></picture></a></div>{{if .Winner}}<aside class="winner"><h2>انتخاب فروشگاه</h2><img src="{{image .Winner.Image}}" alt="{{.Winner.Name}}"><div class="winner-info"><strong class="winner-price">{{.Winner.Price}} تومان</strong></div><a href="{{.Winner.URL}}">مشاهده محصول</a></aside>{{end}}</div>{{end}}{{end}}{{end}}
{{if eq .Kind "product"}}<div class="breadcrumbs"><a href="/">خانه</a><span>‹</span><a href="/shop">همه محصولات</a></div><div class="product-layout"><div class="product-gallery"><div class="gallery-thumbs" aria-hidden="true"><img src="{{image .Image}}" alt=""></div><div class="gallery-main"><img src="{{image .Image}}" alt="{{.Title}}" fetchpriority="high"></div></div><section class="product-detail">{{if .Brand}}<p class="brand-name">{{.Brand}}</p>{{end}}<h1>{{.Title}}</h1>{{if .Category}}<p class="muted section">{{.Category}}</p>{{end}}<div class="detail-price section"><p class="price">{{.Price}} <small>تومان</small></p></div><p class="prose">{{.Message}}</p><p class="small muted section" role="status">گزینه‌های خرید و موجودی در حال آماده‌سازی است…</p></section></div>
{{else if eq .Kind "loading"}}<section class="ssr-page-loading card-box section" aria-busy="true"><h1>{{.Title}}</h1><p class="prose section">{{.Message}}</p><div class="customer-skeleton-grid" role="status" aria-label="در حال دریافت اطلاعات"><span class="customer-skeleton"></span><span class="customer-skeleton"></span><span class="customer-skeleton"></span></div></section>
{{else if eq .Kind "article"}}<article class="article-page content-page"><nav class="breadcrumbs"><a href="/">خانه</a><span>‹</span><a href="/blog">مجله و راهنمای خرید</a></nav><header class="article-header"><p class="article-eyebrow">مجله {{.Name}}</p><h1>{{.Article.Title}}</h1><p class="article-excerpt">{{.Article.Excerpt}}</p><div class="article-meta"><span>{{.Article.Author}}</span><time datetime="{{.Article.PublishedAt.Format "2006-01-02"}}">{{.Article.PublishedAt.Format "2006/01/02"}}</time></div></header>{{if .Article.Image}}<img class="article-hero" src="{{image .Article.Image}}" alt="{{.Article.Title}}" fetchpriority="high">{{end}}<nav class="article-toc" aria-label="فهرست مقاله"><strong>در این راهنما می‌خوانید</strong>{{range $i,$section:=.Article.Sections}}<a href="#article-section-{{$i}}">{{$section.Heading}}</a>{{end}}</nav><div class="article-body">{{range $i,$section:=.Article.Sections}}<section id="article-section-{{$i}}"><h2>{{$section.Heading}}</h2>{{range $section.Paragraphs}}<p>{{.}}</p>{{end}}</section>{{end}}</div>{{if .Article.Links}}<aside class="article-related"><h2>محصولات و راهنماهای مرتبط</h2><div>{{range .Article.Links}}<a href="{{.URL}}">{{.Label}} <span aria-hidden="true">←</span></a>{{end}}</div></aside>{{end}}<a class="content-back" href="/blog">بازگشت به مجله</a></article>
{{else if eq .Kind "blog"}}<section class="content-page blog-page"><header class="blog-heading"><p class="article-eyebrow">انتخاب آگاهانه، خرید بهتر</p><h1>مجله و راهنمای خرید {{.Name}}</h1><p class="muted">از انتخاب مدل مناسب تا نگهداری؛ راهنماهای کاربردی برای محصولات فروشگاه.</p></header><div class="mag-grid section">{{range .Articles}}<a class="article-card" href="/blog/{{.Slug}}">{{if .Image}}<img src="{{image .Image}}" alt="{{.Title}}" loading="lazy">{{end}}<div><h2>{{.Title}}</h2><p>{{.Excerpt}}</p><span>مطالعه راهنما ←</span></div></a>{{else}}<p class="muted">راهنماهای تازه به‌زودی منتشر می‌شوند.</p>{{end}}</div></section>
{{else if eq .Kind "information"}}<article class="content-page card-box section"><h1>{{.Title}}</h1>{{if .Image}}<img class="article-hero" src="{{image .Image}}" alt="{{.Title}}">{{end}}<p class="prose section">{{.Message}}</p><a class="btn-primary" href="/shop">مشاهده محصولات</a></article>
{{else}}
{{if ne .Kind "home"}}<h1 class="catalog-title">{{.Title}}</h1>{{if .Message}}<p class="prose section">{{.Message}}</p>{{end}}{{end}}
{{if and .Tiles (or (ne .Kind "home") (ne .Template "ulduz-gallery"))}}<div class="{{if eq .Kind "home"}}categories{{else}}collection-grid section{{end}}">{{range .Tiles}}{{if eq $.Kind "home"}}<a class="category-card" href="{{.URL}}">{{if .Image}}<img src="{{image .Image}}" alt="{{.Name}}" loading="lazy">{{end}}<p>{{.Name}}</p></a>{{else}}<a class="collection-tile" href="{{.URL}}"><div class="collection-cover">{{if .Image}}<img src="{{image .Image}}" alt="{{.Name}}" loading="lazy">{{else}}<span class="collection-cover-placeholder" aria-hidden="true"><svg class="icon" viewBox="0 0 24 24"><rect x="4" y="4" width="16" height="16" rx="3"></rect><path d="m5 17 5-5 4 4 3-3 3 4"></path></svg></span>{{end}}</div><div class="collection-copy"><h3>{{.Name}}</h3>{{if .Description}}<p>{{.Description}}</p>{{end}}<span class="collection-bottom"><small>{{.Count}} محصول</small><span aria-hidden="true">←</span></span></div></a>{{end}}{{end}}</div>{{end}}
{{if or (eq .Kind "catalog") (eq .Kind "home")}}<section class="{{if and (eq .Kind "home") (eq .Template "ulduz-gallery")}}ulduz-lead{{else}}section{{end}}">{{if eq .Kind "home"}}{{if eq .Template "ulduz-gallery"}}<div class="ulduz-heading"><h2>تازه‌های اولدوز <span class="ulduz-mini-tag" lang="en">NEW DROP</span></h2><a href="/shop?sort=new">همه رو ببین</a></div>{{else}}<div class="section-heading"><h2>انتخاب‌های فروشگاه</h2><a class="view-all" href="/shop">مشاهده همه</a></div>{{end}}{{else}}<p class="small muted section">{{.Total}} کالا</p>{{end}}{{if .Cards}}<div class="product-grid{{if and (eq .Kind "home") (eq .Template "ulduz-gallery")}} ulduz-lead-grid{{end}}">{{range $index, $card:=.Cards}}<article class="product-card{{if not .Available}} is-unavailable{{end}}"><a class="product-photo" href="{{.URL}}" aria-label="{{.Name}}{{if not .Available}}، ناموجود{{end}}"><img src="{{image .Image}}" alt="{{.Name}}" {{if and (eq $.Template "ulduz-gallery") (eq $.Kind "home") (lt $index 2)}}loading="eager" fetchpriority="high"{{else}}loading="lazy"{{end}}>{{if not .Available}}<span class="card-stock-badge" aria-hidden="true">ناموجود</span>{{end}}</a><a class="product-info" href="{{.URL}}">{{if .Brand}}<p class="product-brand">{{.Brand}}</p>{{end}}<h2 class="product-name">{{.Name}}</h2><div class="price-row">{{if .Available}}<span class="price">{{.Price}} <small class="currency">تومان</small></span>{{else}}<span class="product-stock-label"><span class="stock-status-dot" aria-hidden="true"></span>فعلاً ناموجود</span><span class="product-stock-hint">مشاهدهٔ جزئیات محصول</span>{{end}}</div></a></article>{{end}}</div>{{else}}<div class="empty ssr-empty"><svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><circle cx="10" cy="10" r="6"></circle><path d="m15 15 5 5"></path></svg><h2>محصولی با این انتخاب پیدا نشد</h2><p>عبارت کوتاه‌تر یا دسته‌بندی دیگری را امتحان کنید.</p><a class="btn-primary" href="/shop">دیدن همه محصولات</a></div>{{end}}{{if .NextURL}}<nav class="pagination" aria-label="صفحه‌بندی محصولات"><a class="btn-outline" href="{{.NextURL}}">صفحه بعد</a></nav>{{end}}</section>{{end}}
{{if and (eq .Kind "home") (eq .Template "ulduz-gallery") .Banner}}<section class="ulduz-promo"><div class="ulduz-promo-copy"><span class="ulduz-kicker" lang="en">A LITTLE STAR. A LOT OF YOU.</span><h2>ستش کن،<br><em>با حالِ خودت.</em></h2><p>کرم، زرشکی و یه عالمه انتخاب دوست‌داشتنی.</p><a class="btn-primary" href="/shop">کشف همه محصولات</a></div><div class="ulduz-promo-art"><div class="hero-slider"><a href="{{.Banner.Href}}"><picture>{{if .Banner.MobileImage}}<source media="(max-width:767px)" srcset="{{image .Banner.MobileImage}}">{{end}}<img src="{{image .Banner.Image}}" alt="{{.Banner.Alt}}" loading="lazy"></picture></a></div></div></section>{{end}}
{{if and (eq .Kind "directory") (not .Tiles)}}<div class="empty"><h2>این بخش هنوز موردی ندارد</h2><p>محصولات فروشگاه را بدون محدودیت دسته یا برند ببینید.</p><a class="btn-primary" href="/shop">مشاهده محصولات</a></div>{{end}}
{{if eq .Kind "error"}}<div class="empty"><h2>{{.Title}}</h2><p>{{.Message}}</p><a class="btn-primary" href="/shop">بازگشت به محصولات</a></div>{{end}}
{{end}}</div>`))

// publicSSR renders initial public content from bounded cached catalog reads.
// No session/private data is embedded; transactional product stock is read live.
// BootstrapJSON is safe inside an application/json script because encoding/json
// escapes HTML delimiters and line separators before template.JS is applied.
func (s *Server) publicSSR(r *http.Request, settings shop.Settings) (template.HTML, template.JS) {
	settings = settings.Storefront()
	if settings.Name == "" {
		settings.Name = "فروشگاه"
	}
	config := &ssrConfig{Settings: settings, Collections: []shop.CollectionSummary{}, Taxonomy: shop.Taxonomy{Categories: []shop.Category{}, Brands: []shop.Brand{}}}
	if s.Catalog != nil {
		var group sync.WaitGroup
		var collectionErr, taxonomyErr error
		group.Add(2)
		go func() { defer group.Done(); config.Collections, collectionErr = s.Catalog.Collections(r.Context()) }()
		go func() { defer group.Done(); config.Taxonomy, taxonomyErr = s.Catalog.Taxonomy(r.Context()) }()
		group.Wait()
		if collectionErr != nil || taxonomyErr != nil {
			config = nil
		}
	}
	if config != nil {
		if config.Collections == nil {
			config.Collections = []shop.CollectionSummary{}
		}
		if config.Taxonomy.Categories == nil {
			config.Taxonomy.Categories = []shop.Category{}
		}
		if config.Taxonomy.Brands == nil {
			config.Taxonomy.Brands = []shop.Brand{}
		}
	}
	boot := ssrBootstrap{URL: r.URL.RequestURI(), Config: config}
	view := ssrView{TryOn: settings.Modules["try-it-on"], Template: settings.Theme.Template, Name: settings.Name, Title: "فروشگاه", Kind: "information", Message: "محصولات را ببینید و سفارش خود را در حساب کاربری پیگیری کنید."}
	path := r.URL.Path
	if s.App != nil && (path == "/" || path == "/blog" || strings.HasPrefix(path, "/blog/")) {
		items, err := s.App.Articles(r.Context())
		if err == nil {
			boot.Articles = items
			view.Articles = items
		}
	}
	switch {
	case path == "/blog":
		view.Kind = "blog"
		view.Title = "مجله و راهنمای خرید " + settings.Name
	case strings.HasPrefix(path, "/blog/"):
		var article shop.Article
		err := shop.ErrNotFound
		if s.App != nil {
			article, err = s.App.Article(r.Context(), strings.TrimPrefix(path, "/blog/"))
		}
		if err != nil {
			view = ssrErrorView(errors.Is(err, shop.ErrNotFound))
			boot.Status = 503
			if errors.Is(err, shop.ErrNotFound) {
				boot.Status = 404
			}
		} else {
			boot.Article = &article
			view.Article = &article
			view.Kind = "article"
			view.Title = article.Title
		}
	case strings.HasPrefix(path, "/seller"), strings.HasPrefix(path, "/admin"), strings.HasPrefix(path, "/account"), path == "/checkout", path == "/order", path == "/cart", path == "/payment/result", strings.HasPrefix(path, "/demo-payment/"):
		view.Kind = "loading"
		view.Title = "در حال آماده‌سازی صفحه"
		view.Message = "اطلاعات این بخش به‌صورت امن دریافت می‌شود…"
		switch {
		case strings.HasPrefix(path, "/seller"), strings.HasPrefix(path, "/admin"):
			view.Title = "فضای کار فروشگاه"
		case strings.HasPrefix(path, "/account"):
			view.Title = "حساب کاربری"
		case path == "/order" || path == "/cart":
			view.Title = "سبد خرید"
		case path == "/checkout":
			view.Title = "اطلاعات ارسال سفارش"
		default:
			view.Title = "وضعیت پرداخت"
		}
	case strings.HasPrefix(path, "/products/"):
		slug := strings.TrimPrefix(path, "/products/")
		product, supplied := r.Context().Value(ssrProductKey{}).(shop.Product)
		if (!supplied || product.Slug != slug) && s.App == nil {
			view = ssrErrorView(false)
			break
		}
		var err error
		if !supplied || product.Slug != slug {
			product, err = s.App.ProductBySlug(r.Context(), slug)
		}
		if err != nil || !product.Active {
			view = ssrErrorView(err == nil || errors.Is(err, shop.ErrNotFound))
			boot.Status = 503
			if err == nil || errors.Is(err, shop.ErrNotFound) {
				boot.Status = 404
			}
			break
		}
		boot.Product = &product
		view.Kind = "product"
		view.Title = product.Name
		view.Image = product.Image
		view.Brand = product.Brand
		view.Category = product.Category
		view.Message = product.Description
		view.Price = ssrMoney(publicVariantPrice(product, ssrVariant(product.Variants), settings))
	case path == "/brands" || path == "/manufacturers":
		view.Kind = "directory"
		view.Title = "برندهای فروشگاه"
		if config != nil {
			for _, brand := range config.Taxonomy.Brands {
				if brand.Active {
					view.Tiles = append(view.Tiles, ssrTile{Name: brand.Name, Image: brand.Logo, URL: "/shop?brand=" + url.QueryEscape(brand.Name), Count: brand.ProductCount})
				}
			}
		}
	case path == "/categories":
		view.Kind = "directory"
		view.Title = "دسته‌بندی محصولات"
		if config != nil {
			for _, category := range config.Taxonomy.Categories {
				if category.Active && category.ParentID == nil {
					view.Tiles = append(view.Tiles, ssrTile{Name: category.Name, Image: category.Image, URL: "/shop?category=" + url.QueryEscape(category.Name), Count: category.ProductCount})
				}
			}
		}
	case path == "/collections/all":
		view.Kind = "directory"
		view.Title = "کالکشن‌های فروشگاه"
		if settings.Theme.Template == "hamid-diamond" {
			view.Title = "کلکسیون‌های فروشگاه"
		}
		if config != nil {
			for _, summary := range config.Collections {
				if summary.Collection.Active {
					view.Tiles = append(view.Tiles, ssrTile{Name: summary.Collection.Name, Image: summary.Collection.Image, Description: summary.Collection.Description, URL: "/collections/" + url.PathEscape(summary.Collection.Slug), Count: summary.Count})
				}
			}
		}
	case path == "/" || path == "/shop" || path == "/search" || path == "/flashsales" || path == "/outlet" || strings.HasPrefix(path, "/category/") || strings.HasPrefix(path, "/collections/"):
		view.Kind = "catalog"
		view.Title = "همه محصولات"
		if s.Catalog == nil {
			view = ssrErrorView(false)
			break
		}
		query, err := ssrCatalogQuery(r, config)
		if err != nil {
			view.Kind = "catalog"
			view.Message = "فیلترها را بررسی کنید یا همه محصولات را ببینید."
			break
		}
		if path == "/" {
			view.Kind = "home"
			view.Title = settings.Name
			query = shop.CatalogQuery{Limit: 8, Sort: "popular"}
			banners := settings.PublicBanners()
			if len(banners) > 0 {
				view.Banner = &banners[0]
				if view.Banner.Href == "" {
					view.Banner.Href = "/shop"
				}
			}
			if len(banners) > 1 {
				view.Inset = &banners[1]
			}
			if config != nil {
				for _, category := range config.Taxonomy.Categories {
					if category.Active && category.ParentID == nil {
						view.Tiles = append(view.Tiles, ssrTile{Name: category.Name, Image: category.Image, URL: "/shop?category=" + url.QueryEscape(category.Name)})
					}
				}
			}
		}
		if query.Category != "" {
			view.Title = query.Category
		} else if query.Brand != "" {
			view.Title = "محصولات " + query.Brand
		} else if query.Search != "" {
			view.Title = "جستجو برای «" + query.Search + "»"
		}
		if path == "/flashsales" {
			view.Title = "شگفت‌انگیزها"
		}
		if path == "/outlet" {
			view.Title = "اوتلت"
		}
		if path == "/" {
			home, err := s.homeCatalog(r.Context(), settings.Theme.Template)
			if err != nil {
				view = ssrErrorView(false)
				break
			}
			boot.Home = home
			view.Total = home.Popular.Total
			view.Cards = ssrCards(home.Popular.Products[:min(8, len(home.Popular.Products))])
			if settings.Theme.Template == "ulduz-gallery" || settings.Theme.Template == "hamid-diamond" || settings.Theme.Template == "lenz-studio" {
				view.Cards = ssrCards(home.Newest.Products[:min(8, len(home.Newest.Products))])
			}
			if settings.Theme.Template == "hamid-diamond" {
				view.Cards = view.Cards[:min(4, len(view.Cards))]
			}
			break
		}
		facets, _ := s.Catalog.Facets(r.Context())
		if strings.HasPrefix(path, "/collections/") {
			page, e := s.Catalog.Collection(r.Context(), strings.TrimPrefix(path, "/collections/"), query)
			if e != nil {
				view = ssrErrorView(errors.Is(e, shop.ErrNotFound))
				if errors.Is(e, shop.ErrNotFound) {
					boot.Status = 404
				}
				break
			}
			view.Title = page.Collection.Name
			view.Message = page.Collection.Description
			view.Total = page.Total
			view.Cards = ssrCards(page.Products)
			view.NextURL = ssrNextURL(r, page.NextCursor)
			boot.Catalog = struct {
				shop.CollectionPage
				Facets shop.CatalogFacets `json:"facets"`
			}{page, facets}
		} else {
			page, e := s.Catalog.Products(r.Context(), query)
			if e != nil {
				view = ssrErrorView(false)
				break
			}
			view.Total = page.Total
			view.Cards = ssrCards(page.Products)
			view.NextURL = ssrNextURL(r, page.NextCursor)
			if path != "/" {
				boot.Catalog = struct {
					shop.CatalogPage
					Facets shop.CatalogFacets `json:"facets"`
				}{page, facets}
			}
		}
	case path == "/login":
		view.Kind = "loading"
		view.Title = "ورود یا ساخت حساب"
		view.Message = "روش‌های ورود در حال آماده‌سازی است…"
	default:
		for slug, item := range map[string][2]string{"about": {"درباره فروشگاه", "انتخاب‌های تازه برای سبک زندگی شما؛ محصولات را با مشخصات و تصاویر روشن بررسی کنید."}, "terms": {"قوانین و مقررات", "مبلغ نهایی، هزینه ارسال و تخفیف پیش از پرداخت نمایش داده می‌شود. وضعیت سفارش را از حساب کاربری دنبال کنید."}, "returns": {"شرایط بازگشت کالا", "برای درخواست بازگشت، سفارش تحویل‌شده را در حساب کاربری انتخاب کنید."}, "shopping-guide": {"راهنمای خرید", "محصول، رنگ و سایز موجود را انتخاب کنید و پس از ورود، نشانی و روش پرداخت را مشخص کنید."}, "contact": {"تماس با فروشگاه", "برای پیگیری خرید، بخش سفارش‌ها را در حساب کاربری باز کنید."}, "faq": {"پرسش‌های متداول", "راهنمای خرید، پرداخت و پیگیری سفارش را در این بخش بخوانید."}} {
			if path == "/pages/"+slug {
				view.Title, view.Message = item[0], item[1]
			}
		}
		if page, ok := settings.ContentPages[strings.TrimPrefix(path, "/pages/")]; ok && strings.HasPrefix(path, "/pages/") {
			view.Title, view.Message = page.Title, page.Body
		}
		if path == "/blog" || strings.HasPrefix(path, "/blog/") {
			view.Title = "مجله مد و سبک زندگی"
			view.Message = "راهنمای انتخاب، ترکیب و نگهداری محصولات فروشگاه."
		}
	}
	if view.Kind == "error" && boot.Status == 0 {
		boot.Status = 503
	}
	if view.Kind == "home" && len(view.Cards) > 0 {
		view.Winner = &view.Cards[0]
	}
	var buffer bytes.Buffer
	pageTemplate := publicSSRTemplate
	if view.Kind == "home" && view.Template == "hamid-diamond" {
		pageTemplate = hamidSSRTemplate
	}
	if view.Kind == "home" && view.Template == "lenz-studio" {
		pageTemplate = lenzSSRTemplate
	}
	if err := pageTemplate.Execute(&buffer, view); err != nil {
		buffer.Reset()
		_ = publicSSRTemplate.Execute(&buffer, ssrErrorView(false))
	}
	encoded, err := json.Marshal(boot)
	if err != nil {
		encoded = []byte(`{}`)
	}
	return template.HTML(buffer.String()), template.JS(encoded) //nolint:gosec // Template-rendered HTML and HTML-escaped JSON are intentionally trusted.
}

func ssrCatalogQuery(r *http.Request, config *ssrConfig) (shop.CatalogQuery, error) {
	clone := r.Clone(r.Context())
	u := *r.URL
	values := u.Query()
	values.Set("limit", "24")
	switch values.Get("sort") {
	case "new":
		values.Set("sort", "newest")
	case "cheap":
		values.Set("sort", "price-asc")
	case "expensive":
		values.Set("sort", "price-desc")
	}
	if values.Get("stock") == "1" {
		values.Set("available", "1")
	}
	if r.URL.Path == "/flashsales" || r.URL.Path == "/outlet" {
		values.Set("discounted", "1")
	}
	if strings.HasPrefix(r.URL.Path, "/category/") {
		slug := strings.TrimPrefix(r.URL.Path, "/category/")
		name := map[string]string{"men": "لباس مردانه", "women": "لباس زنانه", "kids": "محصولات بچه گانه", "home": "لوازم خانه"}[slug]
		if config != nil {
			for _, category := range config.Taxonomy.Categories {
				if category.Slug == slug {
					name = category.Name
					break
				}
			}
		}
		if name == "" {
			name = slug
		}
		values.Set("category", name)
	}
	u.RawQuery = values.Encode()
	clone.URL = &u
	query, err := catalogQuery(clone)
	if err != nil {
		return query, err
	}
	if query.Min > 100_000_000_000_000 || query.Max > 100_000_000_000_000 {
		return query, shop.ErrInvalid
	}
	query.Min *= 10
	query.Max *= 10
	return query, nil
}
func ssrNextURL(r *http.Request, cursor string) string {
	if cursor == "" {
		return ""
	}
	u := *r.URL
	values := u.Query()
	values.Set("cursor", cursor)
	u.RawQuery = values.Encode()
	return u.RequestURI()
}
func ssrImage(value string) string {
	if value != "" && shop.LocalImage(value) {
		return value
	}
	return "/assets/images/category-1.png"
}
func ssrVariant(variants []shop.Variant) shop.Variant {
	available := slices.DeleteFunc(slices.Clone(variants), func(v shop.Variant) bool { return v.Stock <= 0 })
	if len(available) > 0 {
		variants = available
	}
	if len(variants) == 0 {
		return shop.Variant{}
	}
	best := variants[0]
	for _, v := range variants[1:] {
		if v.Price < best.Price {
			best = v
		}
	}
	return best
}
func ssrCards(products []shop.ProductCard) []ssrCard {
	out := make([]ssrCard, 0, len(products))
	for _, p := range products {
		variant := ssrVariant(p.Variants)
		out = append(out, ssrCard{Name: p.Name, Brand: p.Brand, Image: p.Image, URL: "/products/" + url.PathEscape(p.Slug), Price: ssrMoney(variant.Price), Available: p.Active && variant.Stock > 0})
	}
	return out
}
func ssrMoney(value int64) string {
	raw := strconv.FormatInt(value/10, 10)
	var grouped strings.Builder
	for i, c := range raw {
		if i > 0 && (len(raw)-i)%3 == 0 {
			grouped.WriteRune('٬')
		}
		if c >= '0' && c <= '9' {
			grouped.WriteRune([]rune("۰۱۲۳۴۵۶۷۸۹")[c-'0'])
		} else {
			grouped.WriteRune(c)
		}
	}
	return grouped.String()
}
func ssrErrorView(missing bool) ssrView {
	if missing {
		return ssrView{Kind: "error", Title: "این مورد در دسترس نیست", Message: "ممکن است این صفحه حذف شده یا نشانی آن تغییر کرده باشد."}
	}
	return ssrView{Kind: "error", Title: "دریافت اطلاعات انجام نشد", Message: "کمی بعد دوباره تلاش کنید یا به محصولات فروشگاه برگردید."}
}
