//go:build integration

package store_test

import (
	"context"
	"encoding/json"
	"errors"
	kitpg "github.com/PouryDev/server-infrastructure/gokit/postgres"
	"github.com/PouryDev/storefront/internal/adapter/store"
	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/PouryDev/storefront/migrations"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"io/fs"
	"os"
	"strings"
	"testing"
)

func TestDynamicAttributeInventoryAndProjectionRealPostgres(t *testing.T) {
	db, err := kitpg.Connect(t.Context(), kitpg.Config{URL: os.Getenv("DATABASE_URL"), MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rollback := errors.New("rollback attributes fixtures")
	err = db.WithTx(t.Context(), func(ctx context.Context) error {
		q := db.Querier(ctx)
		schema := "attributes_it_" + strings.ReplaceAll(uuid.NewString(), "-", "")
		if _, err := q.Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize()); err != nil {
			return err
		}
		if _, err := q.Exec(ctx, "SET LOCAL search_path TO "+pgx.Identifier{schema}.Sanitize()); err != nil {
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
			if _, err = q.Exec(ctx, strings.Split(string(body), "-- +goose Down")[0], pgx.QueryExecModeSimpleProtocol); err != nil {
				return err
			}
		}
		repo := &store.Store{DB: db}
		p := shop.Product{ID: "dynamic", Slug: "dynamic", Name: "تابلو", Active: true, Attributes: []shop.ProductAttribute{{ID: "design", Name: "طرح", Options: []shop.AttributeOption{{ID: "rose", Value: "گل"}, {ID: "sea", Value: "دریا"}}}, {ID: "material", Name: "جنس", Options: []shop.AttributeOption{{ID: "wood", Value: "چوب"}}}}, Variants: []shop.Variant{{ID: "rose-wood", Price: 40000, Stock: 7, Attributes: map[string]string{"design": "rose", "material": "wood"}}, {ID: "sea-wood", Price: 70000, Stock: 2, Attributes: map[string]string{"design": "sea", "material": "wood"}}}}
		p.NormalizeVariantLabels()
		if err := repo.SaveProduct(ctx, p); err != nil {
			return err
		}
		// Reserve one combination independently; saving a stale editor with a
		// stock delta must not resurrect units sold since that editor opened.
		if _, err := q.Exec(ctx, "UPDATE shop_variants SET stock=stock-2 WHERE id='rose-wood'"); err != nil {
			return err
		}
		delta := 1
		p.Variants[0].StockChange = &delta
		p.Variants[0].Stock = 8
		p.Attributes[0].Options[0].Value = "گل رز"
		p.NormalizeVariantLabels()
		if err := repo.SaveProduct(ctx, p); err != nil {
			return err
		}
		loaded, err := repo.Product(ctx, p.ID)
		if err != nil {
			return err
		}
		if loaded.Variants[0].Stock != 6 || loaded.Variants[1].Stock != 2 || loaded.Variants[1].Price != 70000 || loaded.Variants[0].ID != "rose-wood" {
			t.Fatal("independent inventory or delta lost")
		}
		var raw []byte
		if err := q.QueryRow(ctx, "SELECT data FROM shop_catalog_cards WHERE product_id='dynamic'").Scan(&raw); err != nil {
			return err
		}
		var card shop.ProductCard
		if err := json.Unmarshal(raw, &card); err != nil {
			return err
		}
		if len(card.Attributes) != 2 || card.Attributes[0].Options[0].Value != "گل رز" || card.Variants[0].Attributes["design"] != "rose" || card.Variants[0].Stock != 6 {
			t.Fatal("projection omitted dynamic schema or live stock")
		}
		p.Variants = p.Variants[1:]
		if err := repo.SaveProduct(ctx, p); err != nil {
			return err
		}
		var historical int
		if err := q.QueryRow(ctx, "SELECT stock FROM shop_variants WHERE id='rose-wood'").Scan(&historical); err != nil {
			return err
		}
		if historical != 6 {
			t.Fatal("historical variant lost")
		}
		loaded, err = repo.Product(ctx, p.ID)
		if err != nil || len(loaded.Variants) != 1 {
			t.Fatal("removed combination remains sellable", err)
		}
		// Incomplete imported drafts retain their exact price and stock. The
		// database must reject publication and direct low-price writes as well.
		draft := shop.Product{ID: "draft", Slug: "draft", Name: "Draft", Variants: []shop.Variant{{ID: "draft-v", Price: 4900, Stock: 5}}}
		if err := repo.SaveProduct(ctx, draft); err != nil {
			return err
		}
		if _, err := q.Exec(ctx, "SET CONSTRAINTS ALL IMMEDIATE; SET CONSTRAINTS ALL DEFERRED"); err != nil {
			return err
		}
		for _, statement := range []string{
			`UPDATE shop_products SET data=jsonb_set(data,'{active}','true') WHERE id='draft'`,
			`UPDATE shop_variants SET price=4900 WHERE id='sea-wood'`,
			`UPDATE shop_variants SET price=-1 WHERE id='draft-v'`,
		} {
			if _, err := q.Exec(ctx, "SAVEPOINT invalid_price"); err != nil {
				return err
			}
			_, rejected := q.Exec(ctx, statement+"; SET CONSTRAINTS ALL IMMEDIATE")
			var constraintError *pgconn.PgError
			if !errors.As(rejected, &constraintError) || constraintError.Code != "23514" {
				t.Fatal("database accepted invalid published/negative price", statement)
			}
			if _, err := q.Exec(ctx, "ROLLBACK TO SAVEPOINT invalid_price; RELEASE SAVEPOINT invalid_price"); err != nil {
				return err
			}
		}
		draft.Active = true
		draft.Variants[0].Price = 20000
		if err := repo.SaveProduct(ctx, draft); err != nil {
			return err
		}
		if _, err := q.Exec(ctx, "SET CONSTRAINTS ALL IMMEDIATE"); err != nil {
			return err
		}
		settings := shop.Settings{Name: "Jemeh", Modules: map[string]bool{}, Theme: shop.Theme{Template: "jemeh-shop", Mode: "dark", Primary: "#bf224a", Accent: "#fb7185"}}
		if err := repo.SaveSettings(ctx, settings); err != nil {
			return err
		}
		config, _, err := repo.CatalogConfig(ctx)
		if err != nil {
			return err
		}
		if config.Theme != settings.Theme {
			t.Fatal("public projection lost the selected storefront template", config.Theme)
		}
		settings.Theme = (shop.Theme{Template: "ulduz-gallery"}).Defaults()
		if err := repo.SaveSettings(ctx, settings); err != nil {
			return err
		}
		config, _, err = repo.CatalogConfig(ctx)
		if err != nil {
			return err
		}
		if config.Theme != settings.Theme {
			t.Fatal("public projection lost Ulduz template", config.Theme)
		}
		settings.Theme = (shop.Theme{Template: "hamid-diamond"}).Defaults()
		if err := repo.SaveSettings(ctx, settings); err != nil {
			return err
		}
		config, _, err = repo.CatalogConfig(ctx)
		if err != nil {
			return err
		}
		if config.Theme != settings.Theme {
			t.Fatal("public projection lost Hamid template", config.Theme)
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}
