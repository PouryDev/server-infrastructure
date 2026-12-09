//go:build integration

package bootstrap

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"
	"time"

	kitpg "github.com/PouryDev/server-infrastructure/gokit/postgres"
	"github.com/PouryDev/storefront/internal/adapter/store"
	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/PouryDev/storefront/migrations"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestHistoricalDemoSeedIsIdempotentAndNeverChangesCurrentStock(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	db, err := kitpg.Connect(ctx, kitpg.Config{URL: os.Getenv("DATABASE_URL"), MaxConns: 2, PreparedStatements: true})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rollback := errors.New("rollback isolated demo seed")
	err = db.WithTx(ctx, func(ctx context.Context) error {
		schema := "storefront_demo_seed_" + strings.ReplaceAll(uuid.NewString(), "-", "")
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
				return err
			}
		}
		repo := &store.Store{DB: db, Secret: []byte(strings.Repeat("d", 32))}
		if err = repo.SaveSettings(ctx, shop.Settings{Name: "Demo seed test", Modules: map[string]bool{"analytics": true}}); err != nil {
			return err
		}
		if err = repo.SaveProduct(ctx, shop.Product{ID: "fixture", Slug: "fixture", Name: "Fixture", Category: "لباس مردانه", Brand: "سوپردرای", Active: true, Variants: []shop.Variant{{ID: "fixture-v", Price: 100000, Stock: 7}}}); err != nil {
			return err
		}
		if err = seedBanimodeTaxonomy(ctx, repo); err != nil {
			return err
		}
		categories, err := repo.Categories(ctx)
		if err != nil || len(categories) != 1 || categories[0].Image != "/assets/images/category-1.png" {
			return errors.New("demo category artwork was not assigned")
		}
		brands, err := repo.Brands(ctx)
		if err != nil || len(brands) != 1 || brands[0].Logo != "/assets/images/brand-488.jpg" {
			return errors.New("demo brand artwork was not assigned")
		}
		brands[0].Logo = "/media/merchant-logo.png"
		if _, err = repo.SaveBrand(ctx, brands[0]); err != nil {
			return err
		}
		if err = seedBanimodeTaxonomy(ctx, repo); err != nil {
			return err
		}
		brands, err = repo.Brands(ctx)
		if err != nil || brands[0].Logo != "/media/merchant-logo.png" {
			return errors.New("demo seed overwrote merchant brand artwork")
		}
		var orders, events int64
		for iteration := range 2 {
			if err = seedBanimodeActivity(ctx, repo); err != nil {
				return err
			}
			var orderCount, eventCount int64
			var stock int
			if err = db.Querier(ctx).QueryRow(ctx, "SELECT (SELECT count(*) FROM shop_orders),(SELECT count(*) FROM shop_events),(SELECT stock FROM shop_variants WHERE id='fixture-v')").Scan(&orderCount, &eventCount, &stock); err != nil {
				return err
			}
			if orderCount < 28 || eventCount < 500 || stock != 7 || iteration > 0 && (orderCount != orders || eventCount != events) {
				return errors.New("demo history duplicated or changed current stock")
			}
			orders, events = orderCount, eventCount
		}
		buyer, err := repo.UserByPhone(ctx, "+989120000103")
		if err != nil || buyer.Role != "customer" {
			return errors.New("demo customer missing")
		}
		addresses, err := repo.Addresses(ctx, buyer.ID)
		if err != nil || len(addresses) != 1 {
			return errors.New("demo customer has no saved address")
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}
