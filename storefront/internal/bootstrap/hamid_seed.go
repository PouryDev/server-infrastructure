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

// Explicit local demo fixture. Existing merchant edits and stock survive restarts.
//
//go:embed demofixtures/hamid.json
var hamidCatalog []byte

func initializeHamidSettings(s *shop.Settings) {
	s.Name = "حمید دیاموند"
	s.Theme = (shop.Theme{Template: "hamid-diamond"}).Defaults()
	s.Logo = "/assets/hamid-logo.svg"
	s.Description = "بوتیک حمید دیاموند؛ انتخاب‌های تازه پوشاک زنانه، از استایل روزمره تا مهمانی. شومیز، کت، پیراهن، دامن و شلوار زنانه را با سلیقه خودتان انتخاب کنید."
	s.Announcement = "حمید دیاموند | درخشش به سلیقه شما"
	s.Shipping, s.FreeShipping = 650000, 15000000
	s.Banners = []shop.PromoBanner{
		{ID: "hamid-new-season", Image: "/assets/images/hamid-product-562148-1.jpg", MobileImage: "/assets/images/hamid-product-562148-1.jpg", Alt: "حمید دیاموند؛ انتخاب تازه برای استایل زنانه", Href: "/shop?sort=new", Active: true},
		{ID: "hamid-everyday", Image: "/assets/images/hamid-product-525842-1.jpg", MobileImage: "/assets/images/hamid-product-525842-1.jpg", Alt: "کالکشن روزمره حمید دیاموند؛ راحت و خوش‌پوش", Href: "/collections/everyday", Active: true},
	}
	s.Collections = []shop.Collection{
		{ID: "hamid-amazing", Slug: "amazing", Name: "شگفت‌انگیزهای زنانه", Description: "انتخاب‌های تخفیف‌دار بوتیک", Image: "/assets/images/hamid-product-525842-1.jpg", Mode: "automatic", Rule: shop.CollectionRule{Categories: []string{"شومیز و بلوز زنانه", "کت و بلیزر زنانه", "پیراهن زنانه", "شلوار زنانه"}, Match: "any"}, Active: true, Position: 0},
		{ID: "hamid-everyday", Slug: "everyday", Name: "استایل روزمره", Description: "تیشرت، شومیز و هودی برای هر روز", Image: "/assets/images/hamid-product-562148-1.jpg", Mode: "automatic", Rule: shop.CollectionRule{Categories: []string{"تیشرت و تاپ زنانه", "شومیز و بلوز زنانه", "هودی زنانه"}, Match: "any"}, Active: true, Position: 1},
		{ID: "hamid-occasion", Slug: "occasion", Name: "قرارهای خاص", Description: "پیراهن، کت و دامن برای یک انتخاب متفاوت", Image: "/assets/images/product-536552-1.jpg", Mode: "automatic", Rule: shop.CollectionRule{Categories: []string{"پیراهن زنانه", "کت و بلیزر زنانه", "دامن زنانه"}, Match: "any"}, Active: true, Position: 2},
		{ID: "hamid-essentials", Slug: "essentials", Name: "کمد همیشگی", Description: "شلوار و لباس‌های کاربردی برای ست‌های تازه", Image: "/assets/images/product-553049-1.jpg", Mode: "automatic", Rule: shop.CollectionRule{Categories: []string{"شلوار زنانه", "کاپشن و بامبر زنانه"}, Match: "any"}, Active: true, Position: 3},
	}
	s.ContentPages = map[string]shop.ContentPage{
		"about":          {Title: "درباره حمید دیاموند", Body: "حمید دیاموند یک بوتیک تخصصی پوشاک زنانه است؛ انتخاب‌هایی برای استایل روزمره، محل کار و مهمانی.\nاین نسخه برای تست محلی ساخته شده است. محصولات، قیمت‌ها و موجودی‌ها نمونه هستند و سفارش‌ها ارسال واقعی ندارند."},
		"contact":        {Title: "ارتباط با حمید دیاموند", Body: "اطلاعات تماس واقعی بوتیک هنوز تنظیم نشده است. برای بررسی سفارش‌های آزمایشی از حساب کاربری و برای مدیریت محصولات از پنل فروشنده استفاده کنید.", Links: []shop.ContentLink{{Label: "سفارش‌های من", URL: "/account?tab=orders"}, {Label: "راهنمای خرید", URL: "/pages/shopping-guide"}}},
		"shopping-guide": {Title: "راهنمای خرید و سایز", Body: "محصول زنانه دلخواهتان را پیدا کنید، تصاویر و مشخصات را ببینید و سایز را انتخاب کنید. سپس آن را به سبد اضافه کنید و نشانی و روش ارسال را وارد کنید.\nبرای تکمیل خرید نمونه، درگاه «پرداخت آزمایشی — بدون برداشت وجه» را انتخاب کنید. کد HAMID10 در اولین خرید، ۱۰ درصد تخفیف تا سقف ۲۰۰ هزار تومان می‌دهد؛ حداقل سبد ۵۰۰ هزار تومان است.\nجدول اندازه‌ها، قیمت‌ها و موجودی این نسخه آزمایشی‌اند و پیش از فروش واقعی باید توسط فروشنده تکمیل شوند."},
		"faq":            {Title: "پرسش‌های متداول", Body: "چطور وارد شوم؟ شماره موبایل را وارد کنید؛ کد یک‌بارمصرف در همین نسخه محلی نمایش داده می‌شود و پیامکی ارسال نمی‌شود.\nآیا پرداخت واقعی انجام می‌شود؟ خیر، از درگاه پرداخت آزمایشی استفاده کنید.\nچطور لباسم را پیدا کنم؟ از دسته‌بندی، جستجو و فیلتر سایز، رنگ، قیمت و موجودی استفاده کنید."},
		"returns":        {Title: "شرایط بازگشت کالا", Body: "در نسخه آزمایشی، ثبت درخواست بازگشت سفارش تحویل‌شده از حساب کاربری و بررسی آن در پنل فروشنده امکان‌پذیر است. ارسال و بازپرداخت واقعی انجام نمی‌شود. شرایط فروش واقعی پیش از راه‌اندازی عمومی تعیین خواهد شد."},
		"terms":          {Title: "شرایط استفاده از نسخه آزمایشی", Body: "این فروشگاه فقط برای بررسی محلی حمید دیاموند ساخته شده است. داده‌های کاتالوگ نمونه‌اند و قیمت‌ها به تومان نمایش داده می‌شوند. درگاه پرداخت آزمایشی بدون برداشت وجه است."},
	}
}

func seedHamidCatalog(ctx context.Context, r *store.Store) error {
	var products []shop.Product
	if err := json.Unmarshal(hamidCatalog, &products); err != nil {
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
		if campaign.ID == "hamid-welcome" {
			return nil
		}
	}
	categories, err := r.Categories(ctx)
	if err != nil {
		return err
	}
	images := map[string]string{}
	for _, p := range products {
		if images[shop.NormalizeCatalogLabel(p.Category)] == "" {
			images[shop.NormalizeCatalogLabel(p.Category)] = p.Image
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
	return r.SaveCampaign(ctx, shop.Discount{ID: "hamid-welcome", Code: "HAMID10", Name: "خوش‌آمد به حمید دیاموند", Kind: "percent", Value: 10, Cap: 2_000_000, MinSubtotal: 5_000_000, FirstOrder: true, PerCustomer: 1, Active: true, StartsAt: now.Add(-time.Hour), EndsAt: now.AddDate(1, 0, 0)})
}
