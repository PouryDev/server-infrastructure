package bootstrap

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"time"

	"github.com/PouryDev/storefront/internal/adapter/store"
	"github.com/PouryDev/storefront/internal/domain/shop"
)

// These products are explicitly opted into by a local demo. Existing merchant
// edits, inventory, removed banners and collections survive subsequent boots.
//
//go:embed demofixtures/ulduz.json
var ulduzCatalog []byte

func initializeUlduzSettings(s *shop.Settings) {
	s.Name = "اولدوز گالری"
	s.Theme = (shop.Theme{Template: "ulduz-gallery"}).Defaults()
	s.Logo = "/assets/ulduz-logo.svg"
	s.Description = "اولدوز گالری؛ لباس‌های راحت و انتخاب‌های تازه برای استایل تینیجری. تیشرت، دورس، شلوار و لایه‌های دوست‌داشتنی، با سلیقه خودت."
	s.Announcement = "یه ست تازه، یه حال خوب ✦ به اولدوز گالری خوش اومدی"
	s.Banners = []shop.PromoBanner{{ID: "ulduz-new-season", Image: "/assets/images/ulduz-campaign.jpg", MobileImage: "/assets/images/ulduz-campaign.jpg", Alt: "کرم و زرشکی؛ انتخاب‌های تازه اولدوز", Href: "/shop?sort=new", Active: true}}
	s.Shipping, s.FreeShipping = 650000, 15000000
	s.ContentPages = map[string]shop.ContentPage{
		"about":          {Title: "درباره اولدوز گالری", Body: "اینجا برای سلیقه خودته؛ از تیشرت‌های راحت تا لایه‌هایی که هر روز دوست داری بپوشی. اولدوز گالری دنیایی از انتخاب‌های تازه برای استایل تینیجری است.\nاین نسخه، فروشگاه آزمایشی محلی است. محصولات، قیمت‌ها و موجودی‌ها نمونه‌اند و سفارش‌ها ارسال واقعی ندارند."},
		"shopping-guide": {Title: "راهنمای خرید و انتخاب سایز", Body: "محصولت را پیدا کن، تصویرها و مشخصاتش را ببین و سایز و رنگ دلخواهت را انتخاب کن. موجودی هر ترکیب جداگانه نمایش داده می‌شود. بعد از افزودن به سبد، نشانی و روش ارسال را مشخص کن.\nبرای تست خرید، گزینه پرداخت آزمایشی — بدون برداشت وجه را انتخاب کن. کد Ulduz10 برای اولین خرید نمونه، ۱۰ درصد تخفیف تا سقف ۲۰۰ هزار تومان دارد. حداقل خرید ۵۰۰ هزار تومان است.\nسایزهای این کاتالوگ نمونه‌اند؛ برای فروش واقعی جدول اندازه‌های هر محصول باید توسط فروشنده تکمیل شود."},
		"faq":            {Title: "پرسش‌های متداول", Body: "چطور وارد شوم؟ شماره موبایل را در بخش ورود وارد کن؛ کد ورود در همین نسخه محلی نمایش داده می‌شود و پیامکی ارسال نمی‌شود.\nچطور سفارش را ببینم؟ بعد از خرید به حساب کاربری و بخش سفارش‌ها برو.\nآیا پرداخت واقعی انجام می‌شود؟ خیر؛ برای تست از درگاه آزمایشی استفاده کن.\nچطور لباس دلخواهم را پیدا کنم؟ از جستجو، دسته‌بندی و فیلترهای سایز، رنگ، قیمت و موجودی استفاده کن."},
		"returns":        {Title: "راهنمای بازگشت کالا", Body: "در این فروشگاه آزمایشی می‌توانی درخواست بازگشت سفارش تحویل‌شده را از حساب کاربری ثبت و از پنل فروشنده بررسی کنی. هیچ ارسال یا بازگشت واقعی انجام نمی‌شود. شرایط عملیاتی فروشگاه پیش از شروع فروش واقعی تعیین خواهد شد."},
		"terms":          {Title: "شرایط نسخه آزمایشی", Body: "این نمونه فقط برای بررسی ظاهر و امکانات اولدوز گالری روی سیستم محلی ساخته شده است. اطلاعات محصولات و سفارش‌ها آزمایشی‌اند. پرداخت نمونه بدون برداشت وجه انجام می‌شود. قیمت‌ها در سایت به تومان نمایش داده می‌شوند."},
		"contact":        {Title: "ارتباط با اولدوز گالری", Body: "برای تست مدیریت سفارش‌ها و محصولات از پنل فروشنده استفاده کن. اطلاعات تماس واقعی و کانال پشتیبانی فروشگاه هنوز تنظیم نشده‌اند.", Links: []shop.ContentLink{{Label: "سفارش‌های من", URL: "/account?tab=orders"}, {Label: "راهنمای خرید", URL: "/pages/shopping-guide"}}},
	}
	s.Collections = []shop.Collection{
		{ID: "ulduz-everyday", Slug: "everyday", Name: "هر روز، به سلیقه تو", Description: "تیشرت و لباس‌های راحت برای ست‌های روزمره", Image: "/assets/images/product-588133-1.jpg", Mode: "automatic", Rule: shop.CollectionRule{Categories: []string{"تیشرت"}, Match: "all"}, Active: true, Position: 0},
		{ID: "ulduz-cozy", Slug: "cozy", Name: "نرم و دوست‌داشتنی", Description: "دورس و بافت برای روزهای خنک", Image: "/assets/images/product-561455-1.jpg", Mode: "automatic", Rule: shop.CollectionRule{Categories: []string{"دورس و بافت"}, Match: "all"}, Active: true, Position: 1},
		{ID: "ulduz-layers", Slug: "layers", Name: "ستت رو کامل کن", Description: "شلوار و لایه‌های تازه برای یک ست کامل", Image: "/assets/images/product-553049-1.jpg", Mode: "automatic", Rule: shop.CollectionRule{Categories: []string{"شلوار", "کت و رویه"}, Match: "any"}, Active: true, Position: 2},
	}
}

func seedUlduzCatalog(ctx context.Context, r *store.Store) error {
	var products []shop.Product
	if err := json.Unmarshal(ulduzCatalog, &products); err != nil {
		return err
	}
	for _, p := range products {
		if _, err := r.Product(ctx, p.ID); err == nil {
			continue
		} else if !errors.Is(err, shop.ErrNotFound) {
			return err
		}
		if err := p.Validate(); err != nil {
			return err
		}
		if err := r.SaveProduct(ctx, p); err != nil {
			return err
		}
	}
	campaigns, err := r.Campaigns(ctx, false)
	if err != nil {
		return err
	}
	for _, campaign := range campaigns {
		if campaign.ID == "ulduz-welcome" {
			return nil
		}
	}
	categories, err := r.Categories(ctx)
	if err != nil {
		return err
	}
	images := map[string]string{}
	for _, product := range products {
		if images[shop.NormalizeCatalogLabel(product.Category)] == "" {
			images[shop.NormalizeCatalogLabel(product.Category)] = product.Image
		}
	}
	for _, category := range categories {
		if image := images[shop.NormalizeCatalogLabel(category.Name)]; category.Image == "" && image != "" {
			category.Image = image
			if _, err := r.SaveCategory(ctx, category); err != nil {
				return err
			}
		}
	}
	now := time.Now().UTC()
	article := shop.Article{ID: "ulduz-cream-burgundy", Slug: "cream-and-burgundy", Title: "کرم و زرشکی؛ یه ترکیب به سلیقه تو", Excerpt: "چند ایده ساده برای کنار هم گذاشتن لباس‌های روزمره و ساختن یک ست دوست‌داشتنی.", Image: "/assets/images/ulduz-campaign.jpg", Author: "اولدوز گالری", Published: true, PublishedAt: now, ModifiedAt: now, Sections: []shop.ArticleSection{
		{Heading: "از یه رنگ پایه شروع کن", Paragraphs: []string{"کرم روشن انتخاب راحتی برای شروع یک ست است. می‌توانی آن را با یک لباس زرشکی همراه کنی و باقی رنگ‌ها را ساده نگه داری."}},
		{Heading: "راحتی رو به سلیقه خودت انتخاب کن", Paragraphs: []string{"دورس آزاد با شلوار راحت، یا تیشرت ساده زیر یک رویه، دو راه آسان برای لایه‌پوشی هستند. اندازه و فرم دلخواهت را از مشخصات واقعی هر محصول انتخاب کن."}},
		{Heading: "جزئیات، ست رو کامل می‌کنن", Paragraphs: []string{"برای هماهنگی بیشتر می‌توانی رنگ زرشکی را در یک اکسسوری کوچک تکرار کنی. این‌ها فقط ایده‌اند؛ بهترین انتخاب همان است که خودت با آن احساس خوبی داری."}},
	}, Links: []shop.ContentLink{{Label: "دیدن تازه‌ها", URL: "/shop?sort=new"}, {Label: "راهنمای خرید و سایز", URL: "/pages/shopping-guide"}}}
	if err := article.Validate(); err != nil {
		return err
	}
	if err := r.SaveArticle(ctx, article); err != nil {
		return err
	}
	return r.SaveCampaign(ctx, shop.Discount{ID: "ulduz-welcome", Code: "ULDUZ10", Name: "سلام به اولدوز", Kind: "percent", Value: 10, Cap: 2_000_000, MinSubtotal: 5_000_000, FirstOrder: true, PerCustomer: 1, Active: true, StartsAt: now.Add(-time.Hour), EndsAt: now.AddDate(1, 0, 0)})
}
