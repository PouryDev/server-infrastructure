package bootstrap

import (
	"context"
	"errors"

	"github.com/PouryDev/storefront/internal/adapter/store"
	"github.com/PouryDev/storefront/internal/domain/shop"
)

func initializeLenzSettings(s *shop.Settings) {
	s.Theme = (shop.Theme{Template: "lenz-studio"}).Defaults()
	s.Logo = "/assets/images/lenz/mark.svg"
	s.Description = "لنز استودیو، فروشگاه آزمایشی لنزهای رنگی با امکان پرو زنده و پرو با عکس."
	s.Announcement = "نسخهٔ آزمایشی لنز استودیو · خرید و پرداخت نمونه"
	s.Shipping, s.FreeShipping = 650000, 18000000
	s.ContentPages = map[string]shop.ContentPage{
		"about":          {Title: "دربارهٔ لنز استودیو", Body: "لنز استودیو یک فروشگاه آزمایشی برای کشف و مقایسهٔ رنگ لنز روی چشم شماست. قیمت، موجودی، برند و اطلاعات محصولات ماک هستند. سفارش‌های این نسخه ارسال نمی‌شوند."},
		"contact":        {Title: "ارتباط با لنز استودیو", Body: "این فروشگاه فقط برای تست محلی است و پشتیبانی یا شماره تماس واقعی ندارد."},
		"shopping-guide": {Title: "راهنمای انتخاب رنگ", Body: "برای مقایسهٔ رنگ‌ها در نور یکنواخت روبه‌روی دوربین بایستید. در حالت عکس، تصویر روبه‌رو با چشم‌های باز انتخاب کنید. نتیجه، پیش‌نمایش رنگ است و با نور و رنگ پایهٔ چشم تغییر می‌کند."},
		"returns":        {Title: "ارسال و بازگشت", Body: "هیچ کالایی در این نسخه ارسال نمی‌شود و پرداخت‌ها آزمایشی هستند."},
	}
}

func seedLenzCatalog(ctx context.Context, repo *store.Store) error {
	items := []struct {
		id, name, en, color, badge, description string
		price                                   int64
	}{
		{"olive", "زیتونی مه‌آلود", "MIST OLIVE", "#7D8855", "پرفروش", "زیتونی خاموش با رگه‌های طلایی و دورِ نرم. روی چشم قهوه‌ای جلوه‌ای گرم و روی چشم روشن، ته‌رنگ سبز ملایم دارد.", 6980000},
		{"honey", "عسلی کهربا", "AMBER HONEY", "#A8703C", "انتخاب استودیو", "قهوه‌ای عسلی با رگه‌های کهربایی. انتخابی گرم برای تغییر ظریف در نور طبیعی.", 6580000},
		{"fog", "طوسی مهتاب", "MOON GREY", "#89969C", "تازه", "طوسی نقره‌ای با ته‌رنگ سرد و لبهٔ ملایم. در نور روز جلوهٔ روشن‌تری دارد.", 7380000},
		{"sea", "آبی دریا", "COAST BLUE", "#557E8A", "", "آبی آرام با ته‌رنگ سبز و رگه‌های ظریف. نتیجه در نورهای مختلف متفاوت دیده می‌شود.", 7480000},
		{"hazel", "فندقی خاکی", "EARTH HAZEL", "#87674D", "", "فندقی خاکی با عمق طبیعی برای یک تغییر گرم و کم‌کنتراست.", 6280000},
		{"moss", "سبز خزه‌ای", "SOFT MOSS", "#667754", "", "سبز خزه‌ای با رگه‌های زرد خاموش که روی چشم تیره ظاهری نرم دارد.", 6880000},
	}
	for i, v := range items {
		slug := "lenz-" + v.id
		if _, err := repo.ProductBySlug(ctx, slug); err == nil {
			continue
		} else if !errors.Is(err, shop.ErrNotFound) {
			return err
		}
		art := "/assets/images/lenz/" + v.id + ".jpg"
		p := shop.Product{
			ID: slug, Slug: slug, Name: "لنز رنگی " + v.name, Category: "لنز رنگی", Brand: "لنز استودیو",
			Description: v.description + " این محصول نمونه است و برای خرید واقعی عرضه نمی‌شود.", Active: true,
			Badge: v.badge, Image: art, Images: []string{art},
			Specs:    map[string]string{"کد رنگ": v.en, "محتویات بسته": "یک جفت (نمونه)", "نوع پیش‌نمایش": "پرو زنده و پرو با عکس"},
			Variants: []shop.Variant{{ID: slug + "-tone", Name: v.name, SKU: "LZ-" + v.en[:3], Image: art, Color: v.color, ColorName: v.name, Price: v.price, Stock: 12 + i*4}},
		}
		if err := repo.SaveProduct(ctx, p); err != nil {
			return err
		}
	}
	return nil
}
