package web

import (
	"html/template"
	"strings"
)

func hamidProductName(name string) string {
	for _, marker := range []string{" مدل ", " کد "} {
		name, _, _ = strings.Cut(name, marker)
	}
	return strings.TrimSpace(strings.ReplaceAll(name, " زنانه", ""))
}

// Match the Atelier cover and four-product selection during the initial paint.
var hamidSSRTemplate = template.Must(template.New("hamid").Funcs(template.FuncMap{"image": ssrImage, "productName": hamidProductName}).Parse(`
<div class="container hamid-home hd-atelier-home" data-ssr-content>
<section class="hd-cover" aria-label="منتخب بوتیک حمید دیاموند"><div class="hd-cover-copy"><span class="hd-overline">بوتیک تخصصی پوشاک زنانه</span><h1>لباس،<br><em>به روایت تو.</em></h1><p>برای روزمره‌ای که شبیه هیچ‌کس نیست.</p><a class="hd-discover" href="/shop?sort=new">کشف تازه‌ها <span aria-hidden="true">+</span></a><small lang="en" dir="ltr">CURATED BY HAMID DIAMOND</small></div><div class="hd-cover-visual">{{if .Banner}}<a class="hd-cover-main" href="{{.Banner.Href}}"><picture>{{if .Banner.MobileImage}}<source media="(max-width:767px)" srcset="{{image .Banner.MobileImage}}">{{end}}<img src="{{image .Banner.Image}}" alt="{{.Banner.Alt}}" fetchpriority="high"></picture></a>{{end}}{{if .Inset}}<a class="hd-cover-inset" href="{{.Inset.Href}}"><img src="{{image .Inset.Image}}" alt="{{.Inset.Alt}}" loading="eager"><span lang="en" dir="ltr">THE EVERYDAY EDIT</span></a>{{end}}<span class="hd-cover-seal" aria-hidden="true"><svg class="icon" viewBox="0 0 24 24"><path d="M5 3h14l4 8-11 12L1 11 5 3ZM1 11h22M5 3l3 8 4 12 4-12 3-8"/></svg></span></div></section>
<nav class="hd-category-chips" aria-label="دسته‌بندی سریع"><a class="selected" href="/shop">تمام انتخاب‌ها</a>{{range .Tiles}}<a href="{{.URL}}">{{.Name}}</a>{{end}}</nav>
<section class="hd-newest"><div class="hd-heading"><h2>منتخبِ بوتیک</h2><a href="/shop?sort=new">دیدن همه<span aria-hidden="true">+</span></a></div><div class="product-grid hd-lead-grid">{{range $i,$card:=.Cards}}<article class="product-card hd-editorial-card{{if not .Available}} is-unavailable{{end}}"><a class="product-photo" href="{{.URL}}" aria-label="{{.Name}}"><img src="{{image .Image}}" alt="{{.Name}}" {{if lt $i 2}}loading="eager"{{else}}loading="lazy"{{end}}></a><a class="product-info" href="{{.URL}}"><span class="hd-card-brand">{{.Brand}}</span><h3 class="product-name">{{productName .Name}}</h3><div class="price-row">{{if .Available}}<span class="price">{{.Price}}<small class="currency">تومان</small></span>{{else}}<span class="product-stock-label">فعلاً ناموجود</span>{{end}}</div></a></article>{{end}}</div></section>
</div>`))
