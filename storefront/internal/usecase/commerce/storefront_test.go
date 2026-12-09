package commerce

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

type merchandisingRepo struct {
	Repository
	settings       shop.Settings
	products       []shop.Product
	analyticsCalls int
}

func (r *merchandisingRepo) Settings(context.Context, bool) (shop.Settings, error) {
	b, _ := json.Marshal(r.settings)
	var s shop.Settings
	_ = json.Unmarshal(b, &s)
	return s, nil
}
func (r *merchandisingRepo) SaveSettings(_ context.Context, s shop.Settings) error {
	r.settings = s
	return nil
}
func (r *merchandisingRepo) Products(context.Context) ([]shop.Product, error) { return r.products, nil }
func (r *merchandisingRepo) Atomic(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}
func (*merchandisingRepo) Audit(context.Context, string, string, string) error { return nil }
func (r *merchandisingRepo) Analytics(context.Context, time.Time) (shop.Analytics, error) {
	r.analyticsCalls++
	return shop.Analytics{}, nil
}

type merchandisingPayments struct{}

func (merchandisingPayments) Provider(id string) (PaymentProvider, bool) {
	return merchandisingProvider{}, id == "zibal"
}

type merchandisingProvider struct{}

func (merchandisingProvider) ID() string      { return "zibal" }
func (merchandisingProvider) Available() bool { return true }
func (merchandisingProvider) Request(context.Context, shop.Gateway, PaymentRequest) (PaymentResult, error) {
	return PaymentResult{}, nil
}
func (merchandisingProvider) Verify(context.Context, shop.Gateway, shop.Order) (string, error) {
	return "", nil
}

func merchandisingFixture() (*Service, *merchandisingRepo) {
	r := &merchandisingRepo{settings: shop.Settings{Revision: 4, Name: "فروشگاه", Modules: map[string]bool{"collections": true}, Gateways: []shop.Gateway{{ID: "zibal", Credential: "private-merchant", Enabled: true, Policy: shop.BNPLPolicy{Mode: "all"}}}, GapchiURL: "https://chat.example/widget", GapchiChannel: "private-channel", Torob: shop.TorobSettings{Enabled: true, WebhookToken: "private-torob"}, SnappShop: shop.MarketplaceSettings{Token: "private-snappshop-token-long", Enabled: true}}, products: []shop.Product{{ID: "coat", Active: true}}}
	return New(r, merchandisingPayments{}, "https://store.example"), r
}

func TestSellerCannotOverwriteAdministratorConfiguration(t *testing.T) {
	s, r := merchandisingFixture()
	r.settings.GapchiIdentitySecret = "private-gapchi"
	in := r.settings.Seller()
	in.Name = "نام تازه"
	in.Modules = map[string]bool{"support": true}
	in.GapchiURL = "https://attacker.example/"
	in.GapchiChannel = "attacker"
	in.GapchiIdentitySecret = "attacker"
	in.ClearGapchiIdentitySecret = true
	in.Gateways = []shop.Gateway{{ID: "zibal", Credential: "attacker", Enabled: false}}
	in.Torob = shop.TorobSettings{WebhookToken: "attacker", ClearToken: true}
	in.SnappShop = shop.MarketplaceSettings{Token: "attacker", ClearToken: true}
	if err := s.SaveSettings(context.Background(), shop.User{ID: "seller", Role: "seller"}, in); err != nil {
		t.Fatal(err)
	}
	got := r.settings
	if got.Name != "نام تازه" || got.GapchiURL != "https://chat.example/widget" || got.GapchiChannel != "private-channel" || got.GapchiIdentitySecret != "private-gapchi" || got.Torob.WebhookToken != "private-torob" || got.SnappShop.Token != "private-snappshop-token-long" || got.Gateways[0].Credential != "private-merchant" || !got.Gateways[0].Enabled || got.Modules["support"] {
		t.Fatalf("seller changed administrator settings: %+v", got.Seller())
	}
}

func TestCollectionManagementChecksModuleRevisionProductsAndSlug(t *testing.T) {
	s, r := merchandisingFixture()
	u := shop.User{ID: "seller", Role: "seller"}
	c := shop.Collection{Slug: "winter", Name: "زمستان", ProductIDs: []string{"coat"}, Active: true}
	saved, revision, err := s.SaveCollection(context.Background(), u, 4, c)
	if err != nil || saved.ID == "" || revision != 5 {
		t.Fatalf("save: %+v %d %v", saved, revision, err)
	}
	if _, _, err = s.SaveCollection(context.Background(), u, 4, saved); !errors.Is(err, shop.ErrConflict) {
		t.Fatalf("stale revision: %v", err)
	}
	c.ID = "second"
	if _, _, err = s.SaveCollection(context.Background(), u, 5, c); !errors.Is(err, shop.ErrConflict) {
		t.Fatalf("duplicate slug: %v", err)
	}
	c.Slug = "unknown-product"
	c.ProductIDs = []string{"missing"}
	if _, _, err = s.SaveCollection(context.Background(), u, 5, c); !errors.Is(err, shop.ErrInvalid) {
		t.Fatalf("unknown product: %v", err)
	}
	if _, err = s.DeleteCollection(context.Background(), u, 4, saved.ID); !errors.Is(err, shop.ErrConflict) {
		t.Fatalf("delete stale revision: %v", err)
	}
	if revision, err = s.DeleteCollection(context.Background(), u, 5, saved.ID); err != nil || revision != 6 || len(r.settings.Collections) != 0 {
		t.Fatalf("delete: %d %v", revision, err)
	}
	r.settings.Modules["collections"] = false
	if _, _, err = s.Collections(context.Background(), u); !errors.Is(err, shop.ErrForbidden) {
		t.Fatalf("disabled collections: %v", err)
	}
}

func TestBrandingPreservesPrivateConfigurationAndChecksRevision(t *testing.T) {
	s, r := merchandisingFixture()
	u := shop.User{ID: "seller", Role: "seller"}
	in, err := s.Branding(context.Background(), u)
	if err != nil {
		t.Fatal(err)
	}
	in.Name = "برند جدید"
	in.Theme = shop.Theme{Primary: "#123456", Accent: "#abcdef"}
	in.Banners = []shop.PromoBanner{{ID: "own-brand", Image: "/media/banner", Alt: "کالکشن برند من", Href: "/shop", Active: true}}
	got, err := s.SaveBranding(context.Background(), u, in)
	if err != nil || got.Revision != 5 || got.Theme.Primary != "#123456" || len(got.Banners) != 1 || got.Banners[0].ID != "own-brand" || r.settings.Torob.WebhookToken != "private-torob" || r.settings.Gateways[0].Credential != "private-merchant" {
		t.Fatalf("branding: %+v %v", got, err)
	}
	if _, err = s.SaveBranding(context.Background(), u, in); !errors.Is(err, shop.ErrConflict) {
		t.Fatalf("stale branding: %v", err)
	}
	in.Revision = 5
	in.Theme.Primary = "red; background:url(https://attacker.example)"
	if _, err = s.SaveBranding(context.Background(), u, in); !errors.Is(err, shop.ErrInvalid) {
		t.Fatalf("invalid color: %v", err)
	}
}

func TestBrandingBannerRemovalPersistsEmptyListAndRejectsUnsafeLink(t *testing.T) {
	s, r := merchandisingFixture()
	u := shop.User{ID: "seller", Role: "seller"}
	in, err := s.Branding(context.Background(), u)
	if err != nil {
		t.Fatal(err)
	}
	in.Banners = []shop.PromoBanner{{ID: "unsafe", Image: "/assets/banner.jpg", Alt: "بنر", Href: "javascript:alert(1)", Active: true}}
	if _, err = s.SaveBranding(context.Background(), u, in); err != shop.ErrInvalid {
		t.Fatalf("unsafe link result: %v", err)
	}
	in.Banners = nil
	if _, err = s.SaveBranding(context.Background(), u, in); err != nil {
		t.Fatal(err)
	}
	if r.settings.Banners == nil || len(r.settings.Banners) != 0 {
		t.Fatal("removal must persist an explicit empty list")
	}
}

func TestDisabledAnalyticsDoesNotQueryReadModel(t *testing.T) {
	s, r := merchandisingFixture()
	_, err := s.Analytics(context.Background(), shop.User{Role: "seller"}, time.Now())
	if !errors.Is(err, shop.ErrForbidden) || r.analyticsCalls != 0 {
		t.Fatalf("disabled analytics: %v calls=%d", err, r.analyticsCalls)
	}
}

func TestAdministratorGapchiKeyUpdateRetainsBlankAndSupportsExplicitClear(t *testing.T) {
	s, r := merchandisingFixture()
	r.settings.GapchiIdentitySecret = "original-gapchi-key"
	u := shop.User{ID: "administrator", Role: "admin"}
	in := r.settings.Public()
	if err := s.SaveSettings(context.Background(), u, in); err != nil {
		t.Fatal(err)
	}
	if r.settings.GapchiIdentitySecret != "original-gapchi-key" {
		t.Fatal("blank input removed the signing key")
	}
	in = r.settings.Public()
	in.GapchiIdentitySecret = "replacement-gapchi-key"
	if err := s.SaveSettings(context.Background(), u, in); err != nil {
		t.Fatal(err)
	}
	if r.settings.GapchiIdentitySecret != "replacement-gapchi-key" || !r.settings.Public().GapchiIdentityConfigured {
		t.Fatal("signing key update failed")
	}
	in = r.settings.Public()
	in.ClearGapchiIdentitySecret = true
	if err := s.SaveSettings(context.Background(), u, in); err != nil {
		t.Fatal(err)
	}
	if r.settings.GapchiIdentitySecret != "" || r.settings.Public().GapchiIdentityConfigured || r.settings.ClearGapchiIdentitySecret {
		t.Fatal("explicit key clearing failed")
	}
}
