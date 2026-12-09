package commerce

import (
	"context"
	"slices"
	"strings"

	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/google/uuid"
)

type Branding struct {
	Revision        int                   `json:"revision"`
	Name            string                `json:"name"`
	Logo            string                `json:"logo"`
	Theme           shop.Theme            `json:"theme"`
	Banners         []shop.PromoBanner    `json:"banners"`
	Shipping        int64                 `json:"shipping"`
	FreeShipping    int64                 `json:"freeShipping"`
	DeliveryMethods []shop.DeliveryMethod `json:"deliveryMethods"`
}

func branding(s shop.Settings) Branding {
	banners := slices.Clone(s.Banners)
	if banners == nil {
		banners = []shop.PromoBanner{}
	}
	return Branding{Revision: s.Revision, Name: s.Name, Logo: s.Logo, Theme: s.Theme.Defaults(), Banners: banners, Shipping: s.Shipping, FreeShipping: s.FreeShipping, DeliveryMethods: s.DeliveryMethods}
}

func (s *Service) Branding(ctx context.Context, u shop.User) (Branding, error) {
	if !u.CanManage() {
		return Branding{}, shop.ErrForbidden
	}
	settings, err := s.Settings(ctx)
	return branding(settings), err
}

func (s *Service) SaveBranding(ctx context.Context, u shop.User, in Branding) (Branding, error) {
	if !u.CanManage() {
		return Branding{}, shop.ErrForbidden
	}
	var out Branding
	err := s.repo.Atomic(ctx, func(ctx context.Context) error {
		settings, err := s.repo.Settings(ctx, true)
		if err != nil {
			return err
		}
		if settings.Revision != in.Revision {
			return shop.ErrConflict
		}
		in.Name = strings.TrimSpace(in.Name)
		if in.Name == "" || len(in.Name) > 200 || !shop.LocalImage(in.Logo) || in.Shipping < 0 || in.Shipping > 1_000_000_000_000 || in.FreeShipping < 0 || in.FreeShipping > 1_000_000_000_000_000 {
			return shop.ErrInvalid
		}
		settings.Name, settings.Logo, settings.Theme = in.Name, in.Logo, in.Theme.Defaults()
		settings.Banners = slices.Clone(in.Banners)
		if settings.Banners == nil {
			settings.Banners = []shop.PromoBanner{}
		}
		settings.Shipping, settings.FreeShipping, settings.DeliveryMethods = in.Shipping, in.FreeShipping, in.DeliveryMethods
		if err = settings.Validate(); err != nil {
			return err
		}
		settings.Revision++
		if err = s.repo.SaveSettings(ctx, settings); err != nil {
			return err
		}
		if err = s.repo.Audit(ctx, u.ID, "branding.save", "store"); err != nil {
			return err
		}
		out = branding(settings)
		return nil
	})
	return out, err
}

func (s *Service) Collections(ctx context.Context, u shop.User) ([]shop.Collection, int, error) {
	if !u.CanManage() {
		return nil, 0, shop.ErrForbidden
	}
	settings, err := s.Settings(ctx)
	if err != nil {
		return nil, 0, err
	}
	if !settings.Modules["collections"] {
		return nil, 0, shop.ErrForbidden
	}
	items := slices.Clone(settings.Collections)
	if items == nil {
		items = []shop.Collection{}
	}
	return items, settings.Revision, nil
}

func (s *Service) SaveCollection(ctx context.Context, u shop.User, revision int, c shop.Collection) (shop.Collection, int, error) {
	if !u.CanManage() {
		return c, 0, shop.ErrForbidden
	}
	if c.ID == "" {
		c.ID = uuid.NewString()
	}
	if c.ProductIDs == nil {
		c.ProductIDs = []string{}
	}
	if err := c.Validate(); err != nil {
		return c, 0, err
	}
	c = c.Normalized()
	var nextRevision int
	err := s.repo.Atomic(ctx, func(ctx context.Context) error {
		settings, err := s.repo.Settings(ctx, true)
		if err != nil {
			return err
		}
		if !settings.Modules["collections"] {
			return shop.ErrForbidden
		}
		if settings.Revision != revision {
			return shop.ErrConflict
		}
		if err = s.validateCollectionProducts(ctx, c); err != nil {
			return err
		}
		found := false
		settings.Collections = slices.Clone(settings.Collections)
		for i, before := range settings.Collections {
			if before.Slug == c.Slug && before.ID != c.ID {
				return shop.ErrConflict
			}
			if before.ID == c.ID {
				settings.Collections[i], found = c, true
			}
		}
		if !found {
			settings.Collections = append(settings.Collections, c)
		}
		if err = settings.Validate(); err != nil {
			return err
		}
		settings.Revision++
		if err = s.repo.SaveSettings(ctx, settings); err != nil {
			return err
		}
		if err = s.repo.Audit(ctx, u.ID, "collection.save", c.ID); err != nil {
			return err
		}
		nextRevision = settings.Revision
		return nil
	})
	return c, nextRevision, err
}

func (s *Service) DeleteCollection(ctx context.Context, u shop.User, revision int, id string) (int, error) {
	if !u.CanManage() {
		return 0, shop.ErrForbidden
	}
	var nextRevision int
	err := s.repo.Atomic(ctx, func(ctx context.Context) error {
		settings, err := s.repo.Settings(ctx, true)
		if err != nil {
			return err
		}
		if !settings.Modules["collections"] {
			return shop.ErrForbidden
		}
		if settings.Revision != revision {
			return shop.ErrConflict
		}
		items := make([]shop.Collection, 0, len(settings.Collections))
		found := false
		for _, c := range settings.Collections {
			if c.ID == id {
				found = true
			} else {
				items = append(items, c)
			}
		}
		if !found {
			return shop.ErrNotFound
		}
		settings.Collections = items
		settings.Revision++
		if err = s.repo.SaveSettings(ctx, settings); err != nil {
			return err
		}
		if err = s.repo.Audit(ctx, u.ID, "collection.delete", id); err != nil {
			return err
		}
		nextRevision = settings.Revision
		return nil
	})
	return nextRevision, err
}

type IntegrationStatus struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	State      string `json:"state"`
	Configured bool   `json:"configured"`
	Enabled    bool   `json:"enabled"`
	Endpoint   string `json:"endpoint,omitempty"`
	Note       string `json:"note"`
}

func (s *Service) Integrations(ctx context.Context, u shop.User, gapchiSigning bool) ([]IntegrationStatus, error) {
	if u.Role != "admin" {
		return nil, shop.ErrForbidden
	}
	settings, err := s.Settings(ctx)
	if err != nil {
		return nil, err
	}
	items := []IntegrationStatus{}
	for _, g := range settings.Gateways {
		if g.ID == "demo" {
			continue
		}
		state, note := "needs_credentials", "آداپتور پرداخت موجود است؛ اتصال عملیاتی به اطلاعات پذیرنده و تأیید ارائه‌دهنده نیاز دارد."
		p, exists := s.payments.Provider(g.ID)
		if g.Credential != "" {
			state = "configured"
		}
		if g.Enabled && exists && p.Available() {
			state = "enabled"
		}
		if g.Sandbox {
			state, note = "sandbox", "محیط آزمایشی رسمی؛ بدون برداشت وجه. تأیید پرداخت با پاسخ سرویس انجام می‌شود."
		}
		items = append(items, IntegrationStatus{ID: g.ID, Name: g.Name, Kind: "payment", State: state, Configured: g.Credential != "", Enabled: g.Enabled, Note: note})
	}
	torobState := "ready"
	if settings.Torob.Enabled {
		torobState = "enabled"
	}
	items = append(items, IntegrationStatus{ID: "torob", Name: "ترب", Kind: "catalog", State: torobState, Configured: settings.Torob.WebhookToken != "", Enabled: settings.Torob.Enabled, Endpoint: s.origin + "/torob_api/v3/products", Note: "خروجی نسخه ۳ ترب با تأیید توکن، قیمت و موجودی به‌روز؛ فعال‌سازی نهایی در پنل ترب انجام می‌شود."})
	shopState := "catalog_ready"
	if settings.SnappShop.Enabled && settings.SnappShop.Token != "" {
		shopState = "export_enabled"
	}
	items = append(items, IntegrationStatus{ID: "snappshop", Name: "اسنپ‌شاپ", Kind: "marketplace", State: shopState, Configured: settings.SnappShop.Token != "", Enabled: settings.SnappShop.Enabled, Endpoint: s.origin + "/api/integrations/snappshop/catalog", Note: "خروجی محافظت‌شده کاتالوگ آماده است؛ همگام‌سازی رسمی سفارش و موجودی نیازمند قرارداد API و اطلاعات شریک اسنپ‌شاپ است."})
	gapchiReady := settings.GapchiURL != "" && settings.GapchiChannel != "" && (gapchiSigning || settings.GapchiIdentitySecret != "")
	gapchiState := "needs_configuration"
	if gapchiReady {
		gapchiState = "configured"
	}
	items = append(items, IntegrationStatus{ID: "gapchi", Name: "گپچی", Kind: "support", State: gapchiState, Configured: gapchiReady, Enabled: settings.Modules["support"], Endpoint: s.origin + "/api/support/identity", Note: "نشانی سرویس و slug ابزارک را وارد کنید؛ کلید امضا باید با identity.secret همان پذیرنده گپچی یکسان باشد. دامنه فروشگاه را در allowed_origins ابزارک مجاز کنید. کلید در پایگاه داده رمزنگاری می‌شود."})
	return items, nil
}
