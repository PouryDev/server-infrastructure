package web

import "html/template"

var lenzSSRTemplate = template.Must(template.New("lenz-home").Funcs(template.FuncMap{"image": ssrImage}).Parse(`
<div class="lz-home container" data-ssr-content>
  <section class="lz-hero">
    <div class="lz-hero-copy">
      <span class="lz-kicker" dir="ltr"><i></i> LENZ STUDIO / THE IRIS EDIT</span>
      <h1>رنگی که به<br><em>چشم میاد.</em></h1>
      <p>لنز رنگی رو روی چشم خودت ببین. دو راه برای پرو و یک کالکشن از رنگ‌هایی که زیر نور جان می‌گیرن.</p>
      <div class="lz-hero-actions">{{if .TryOn}}<a class="lz-btn lz-filled" href="/products/lenz-olive?try=live">پرو روی چشم من <span aria-hidden="true">↖</span></a>{{end}}<a class="lz-btn lz-line" href="/shop">دیدن رنگ‌ها</a></div>
      <div class="lz-hero-index" dir="ltr"><span>01</span> <b></b> <span>06</span></div>
    </div>
    <div class="lz-hero-art"><img src="/assets/images/lenz/hero.jpg" alt="نمای نزدیک چشم با لنز زیتونی" fetchpriority="high"><span class="lz-film-mark lz-film-top" aria-hidden="true"></span><span class="lz-film-mark lz-film-bottom" aria-hidden="true"></span><div class="lz-hero-tag"><span dir="ltr">01 / MIST OLIVE</span><strong>زیتونی مه‌آلود</strong></div></div>
  </section>
  {{if .TryOn}}<div class="lz-mode-bar"><div><strong>پرو مجازی</strong><small>پیش از انتخاب، روی چشم خودت ببین.</small></div><a href="/products/lenz-olive?try=live"><i>◉</i> دوربین زنده <span>←</span></a><a href="/products/lenz-olive?try=photo"><i>▧</i> پرو با عکس <span>←</span></a></div>{{end}}
  <section class="lz-collection"><header><div><span class="lz-kicker" dir="ltr"><i></i> THE SHADE LIBRARY</span><h2>کتابخانهٔ رنگ‌ها</h2><p>شش رنگ آزمایشی، از تناژ گرم تا سرد.</p></div><a href="/shop">همهٔ لنزها ←</a></header>
    <div class="product-grid lz-grid">{{range .Cards}}<article class="product-card"><a class="product-photo" href="{{.URL}}"><img src="{{image .Image}}" alt="{{.Name}}" loading="lazy"></a><a class="product-info" href="{{.URL}}"><p class="product-brand">{{.Brand}}</p><h3 class="product-name">{{.Name}}</h3><span class="price">{{.Price}} <small class="currency">تومان</small></span></a></article>{{end}}</div>
  </section>
  <section class="lz-note"><span class="lz-kicker" dir="ltr">A CLOSER LOOK</span><h2>یک رنگ، روی هر چشم کمی متفاوت.</h2><p>در نور یکنواخت دو رنگ رو روی چشم خودت مقایسه کن. این نسخه فقط برای تست طراحی شده و محصولی ارسال نمی‌شه.</p><a href="/pages/shopping-guide">راهنمای انتخاب ←</a></section>
</div>`))
