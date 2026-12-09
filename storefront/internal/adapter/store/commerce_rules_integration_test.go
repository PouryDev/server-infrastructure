//go:build integration

package store_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	kitpg "github.com/PouryDev/server-infrastructure/gokit/postgres"
	"github.com/PouryDev/storefront/internal/adapter/payments"
	"github.com/PouryDev/storefront/internal/adapter/store"
	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/PouryDev/storefront/internal/usecase/commerce"
	"github.com/PouryDev/storefront/internal/usecase/identity"
	"github.com/PouryDev/storefront/migrations"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestCampaignTaxonomyRegionalDeliveryAndPasswordRegistrationRealPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	db, err := kitpg.Connect(ctx, kitpg.Config{URL: os.Getenv("DATABASE_URL"), MaxConns: 2, PreparedStatements: true})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rollback := errors.New("rollback commerce rule fixtures")
	err = db.WithTx(ctx, func(ctx context.Context) error {
		schema := "storefront_rules_" + strings.ReplaceAll(uuid.NewString(), "-", "")
		if _, err := db.Querier(ctx).Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize()); err != nil {
			return err
		}
		if _, err := db.Querier(ctx).Exec(ctx, "SET LOCAL search_path TO "+pgx.Identifier{schema}.Sanitize()); err != nil {
			return err
		}
		files, err := fs.Glob(migrations.FS, "*.sql")
		if err != nil {
			return err
		}
		for _, file := range files {
			body, err := migrations.FS.ReadFile(file)
			if err != nil {
				return err
			}
			if _, err = db.Querier(ctx).Exec(ctx, strings.Split(string(body), "-- +goose Down")[0], pgx.QueryExecModeSimpleProtocol); err != nil {
				return fmt.Errorf("%s: %w", file, err)
			}
		}
		repo := &store.Store{DB: db, Secret: []byte(strings.Repeat("s", 32))}
		settings := shop.Settings{Revision: 1, Name: "test", Modules: map[string]bool{"discounts": true}, Gateways: []shop.Gateway{{ID: "demo", Name: "demo", Credential: "demo", Enabled: true, Policy: shop.BNPLPolicy{Mode: "all"}}}, DeliveryMethods: []shop.DeliveryMethod{{ID: "post", Name: "پست", Kind: "shipping", Enabled: true, Fee: 800000, MinDays: 1, MaxDays: 3, Regions: []shop.DeliveryRegion{{ID: "tehran", Name: "تهران", Provinces: []string{"تهران"}, Fee: 200000, Enabled: true}}}}}
		if err = repo.SaveSettings(ctx, settings); err != nil {
			return err
		}
		app := commerce.New(repo, payments.New(true, "http://shoptest.localhost"), "http://shoptest.localhost")
		seller := shop.User{ID: uuid.NewString(), Phone: "+989120000201", Name: "seller", Role: "seller"}
		if err = repo.SaveUser(ctx, seller); err != nil {
			return err
		}
		parent, err := app.SaveCategory(ctx, seller, shop.Category{Name: "پوشاک", Slug: "clothing", Active: true})
		if err != nil {
			return err
		}
		child, err := app.SaveCategory(ctx, seller, shop.Category{Name: "پیراهن", Slug: "shirts", ParentID: &parent.ID, Active: true})
		if err != nil {
			return err
		}
		product := shop.Product{ID: uuid.NewString(), Name: "پیراهن نمونه", Slug: "sample", CategoryID: child.ID, Tags: []string{"تازه"}, Active: true, Variants: []shop.Variant{{ID: uuid.NewString(), Name: "M", Price: 1000000, Stock: 10}}}
		if err = repo.SaveProduct(ctx, product); err != nil {
			return err
		}
		campaign := shop.Discount{ID: uuid.NewString(), Name: "دسته و تگ", Kind: "percent", Value: 10, Categories: []string{"پوشاك"}, Tags: []string{"تازه"}, StartsAt: time.Now().UTC().Add(-time.Hour), Automatic: true, Active: true}
		if err = app.SaveCampaign(ctx, seller, campaign); err != nil {
			return err
		}
		line := []shop.CartLine{{ProductID: product.ID, VariantID: product.Variants[0].ID, Quantity: 2}}
		quote, err := app.QuoteDelivery(ctx, seller, line, "", shop.DeliverySelection{Province: "تهران", City: "تهران"})
		if err != nil {
			return err
		}
		if quote.Discount != 200000 || quote.Shipping != 200000 || quote.Total != 2000000 || quote.Delivery.RegionID != "tehran" || !slices.Contains(quote.Lines[0].CategoryPath, "پوشاک") {
			return fmt.Errorf("wrong quote: %+v", quote)
		}
		parent.Name = "مد و پوشاک"
		if _, err = app.SaveCategory(ctx, seller, parent); err != nil {
			return err
		}
		campaigns, err := repo.Campaigns(ctx, false)
		if err != nil || len(campaigns) != 1 || !slices.Contains(campaigns[0].Categories, "مد و پوشاک") {
			return fmt.Errorf("campaign rename: %+v %v", campaigns, err)
		}
		quote, err = app.QuoteDelivery(ctx, seller, line, "", shop.DeliverySelection{Province: "تهران", City: "تهران"})
		if err != nil || quote.Discount != 200000 {
			return fmt.Errorf("discount after rename: %+v %v", quote, err)
		}
		spare, err := app.SaveCategory(ctx, seller, shop.Category{Name: "دسته کمپین", Slug: "campaign-only", Active: true})
		if err != nil {
			return err
		}
		campaign.ID = uuid.NewString()
		campaign.Categories = []string{spare.Name}
		if err = app.SaveCampaign(ctx, seller, campaign); err != nil {
			return err
		}
		if err = app.DeleteTaxonomy(ctx, seller, "category", spare.ID, spare.Revision); !errors.Is(err, shop.ErrConflict) {
			return fmt.Errorf("campaign category deletion allowed: %v", err)
		}
		auth, err := identity.New(repo, nil, strings.Repeat("s", 32), false)
		if err != nil {
			return err
		}
		user, token, _, err := auth.Register(ctx, "مشتری نمونه", "09120000202", "sample-password-123", "fixture-ip")
		if err != nil || user.Role != "customer" || token == "" {
			return fmt.Errorf("registration: %+v %v", user, err)
		}
		stored, err := repo.UserByPhone(ctx, user.Phone)
		if err != nil || stored.PasswordHash == "" || stored.PasswordHash == "sample-password-123" {
			return fmt.Errorf("stored password: %v", err)
		}
		logged, _, _, err := auth.Authenticate(ctx, user.Phone, "sample-password-123", "", "fixture-ip")
		if err != nil || logged.ID != user.ID {
			return fmt.Errorf("password login: %v", err)
		}
		if _, _, _, err = auth.Register(ctx, "تکراری", user.Phone, "other-password-123", "fixture-ip"); !errors.Is(err, shop.ErrConflict) {
			return fmt.Errorf("duplicate registration accepted: %v", err)
		}
		if err = repo.CreateUser(ctx, shop.User{ID: uuid.NewString(), Phone: "+989120000203", Role: "admin", Name: "unsafe", PasswordHash: stored.PasswordHash}); err != nil {
			return err
		}
		forced, err := repo.UserByPhone(ctx, "+989120000203")
		if err != nil || forced.Role != "customer" {
			return fmt.Errorf("role elevation accepted: %+v %v", forced, err)
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}
