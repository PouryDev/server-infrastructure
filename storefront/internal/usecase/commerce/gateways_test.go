package commerce_test

import (
	"context"
	"errors"
	"github.com/PouryDev/storefront/internal/adapter/payments"
	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/PouryDev/storefront/internal/usecase/commerce"
	"testing"
)

type gatewayRepo struct {
	commerce.Repository
	settings shop.Settings
}

func (r *gatewayRepo) Settings(context.Context, bool) (shop.Settings, error) { return r.settings, nil }
func (r *gatewayRepo) SaveSettings(_ context.Context, s shop.Settings) error {
	r.settings = s
	return nil
}
func (r *gatewayRepo) Atomic(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}
func (r *gatewayRepo) Audit(context.Context, string, string, string) error { return nil }
func TestGatewayAdditionRemovalCredentialsAndAdministratorBoundary(t *testing.T) {
	ctx := t.Context()
	admin := shop.User{ID: "admin", Role: "admin"}
	r := &gatewayRepo{settings: shop.Settings{Revision: 1, Name: "فروشگاه", Gateways: []shop.Gateway{}}}
	registry := payments.New(false, "https://store.example")
	s := commerce.New(r, registry, "https://store.example")
	in := r.settings.Public()
	in.Gateways = []shop.Gateway{{ID: "zibal", Name: "پرداخت با زیبال", Enabled: true, CredentialUpdates: map[string]string{"merchant": "real-merchant"}, Policy: shop.BNPLPolicy{Mode: "all"}}}
	if err := s.SaveSettings(ctx, admin, in); err != nil {
		t.Fatal(err)
	}
	if len(r.settings.Gateways) != 1 || r.settings.Gateways[0].Credential != "real-merchant" || r.settings.Gateways[0].Name != "پرداخت با زیبال" {
		t.Fatal("add failed")
	}
	in = r.settings.Public()
	in.Gateways[0].Name = "نام تازه"
	if err := s.SaveSettings(ctx, admin, in); err != nil {
		t.Fatal(err)
	}
	if r.settings.Gateways[0].Credential != "real-merchant" {
		t.Fatal("blank credential erased stored secret")
	}
	in = r.settings.Public()
	in.Gateways = nil
	if err := s.SaveSettings(ctx, shop.User{Role: "seller"}, in); err != nil {
		t.Fatal(err)
	}
	if len(r.settings.Gateways) != 1 {
		t.Fatal("seller removed administrator gateway")
	}
	in = r.settings.Public()
	in.Gateways[0].ClearCredential = true
	if err := s.SaveSettings(ctx, admin, in); !errors.Is(err, shop.ErrInvalid) {
		t.Fatal("enabled credentials cleared", err)
	}
	in.Gateways[0].Enabled = false
	if err := s.SaveSettings(ctx, admin, in); err != nil {
		t.Fatal(err)
	}
	if r.settings.Gateways[0].Credential != "" {
		t.Fatal("explicit clear ignored")
	}
	in = r.settings.Public()
	in.Gateways = nil
	if err := s.SaveSettings(ctx, admin, in); err != nil {
		t.Fatal(err)
	}
	if len(r.settings.Gateways) != 0 {
		t.Fatal("remove failed")
	}
	in = r.settings.Public()
	in.Gateways = []shop.Gateway{{ID: "fake", Name: "جعلی", Policy: shop.BNPLPolicy{Mode: "all"}}}
	if err := s.SaveSettings(ctx, admin, in); !errors.Is(err, shop.ErrInvalid) {
		t.Fatal("unknown provider accepted")
	}
	if _, err := s.GatewayOptions(shop.User{Role: "seller"}); !errors.Is(err, shop.ErrForbidden) {
		t.Fatal("seller read administrative options")
	}
}
func TestSandboxMetadataAndPartialBNPLSecrets(t *testing.T) {
	admin := shop.User{Role: "admin"}
	r := &gatewayRepo{settings: shop.Settings{Revision: 1, Name: "فروشگاه"}}
	s := commerce.New(r, payments.New(true, "http://local"), "http://local")
	in := r.settings
	in.Gateways = []shop.Gateway{{ID: "zarinpal", Name: "آزمایش", Enabled: true, BNPL: true, Sandbox: false, Credential: "fake", Policy: shop.BNPLPolicy{Mode: "all"}}}
	if err := s.SaveSettings(t.Context(), admin, in); err != nil {
		t.Fatal(err)
	}
	g := r.settings.Gateways[0]
	if !g.Sandbox || g.BNPL || g.Credential != "provider-sandbox" {
		t.Fatal("forged adapter metadata survived")
	}
	s = commerce.New(r, payments.New(false, "https://store.example"), "https://store.example")
	r.settings.Gateways = []shop.Gateway{{ID: "tara", Name: "تارا", BNPL: true, Credential: `{"username":"user","password":"original","serviceId":"123"}`, Policy: shop.BNPLPolicy{Mode: "all"}}}
	in = r.settings.Public()
	in.Gateways[0].Enabled = true
	in.Gateways[0].CredentialUpdates = map[string]string{"password": "replacement"}
	if err := s.SaveSettings(t.Context(), admin, in); err != nil {
		t.Fatal(err)
	}
	c := r.settings.Gateways[0].Credential
	if c != `{"password":"replacement","serviceId":"123","username":"user"}` {
		t.Fatal("partial update lost fields")
	}
	if len(r.settings.Public().Gateways[0].CredentialUpdates) != 0 || r.settings.Public().Gateways[0].Credential != "" {
		t.Fatal("secret leaked")
	}
}
