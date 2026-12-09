//go:build integration

package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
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

func TestCatalogProjectionTransactionsAndOutbox(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db, err := kitpg.Connect(ctx, kitpg.Config{URL: os.Getenv("DATABASE_URL"), MaxConns: 2, PreparedStatements: true})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rollback := errors.New("rollback catalog projection fixtures")
	err = db.WithTx(ctx, func(ctx context.Context) error {
		schema := "storefront_catalog_" + strings.ReplaceAll(uuid.NewString(), "-", "")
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
		apply := func(file string) error {
			body, err := migrations.FS.ReadFile(file)
			if err != nil {
				return err
			}
			_, err = db.Querier(ctx).Exec(ctx, strings.Split(string(body), "-- +goose Down")[0], pgx.QueryExecModeSimpleProtocol)
			if err != nil {
				return fmt.Errorf("%s: %w", file, err)
			}
			return nil
		}
		for _, file := range files {
			if file < "20261123000002_catalog_read_model.sql" {
				if err = apply(file); err != nil {
					return err
				}
			}
		}
		r := &store.Store{DB: db, Secret: []byte(strings.Repeat("c", 32))}
		settings := shop.Settings{Revision: 1, Name: "catalog", Modules: map[string]bool{"collections": true, "support": true}, Gateways: []shop.Gateway{{ID: "zibal", Enabled: true, Credential: "private-merchant"}}, GapchiIdentitySecret: "private-chat", Torob: shop.TorobSettings{WebhookToken: "private-torob"}, SnappShop: shop.MarketplaceSettings{Token: "private-snapp"}, Collections: []shop.Collection{
			{ID: "manual", Slug: "manual", Name: "Manual", Active: true, ProductIDs: []string{"old", "coat"}},
			{ID: "sale", Slug: "sale", Name: "Sale", Active: true, Mode: "automatic", Rule: shop.CollectionRule{Categories: []string{"كفش‌ زنانه"}, Tags: []string{"تخفیف"}, Match: "any"}},
		}}
		if err = r.SaveSettings(ctx, settings); err != nil {
			return err
		}
		products := []shop.Product{
			{ID: "old", Slug: "old", Name: "Old", Active: true, Variants: []shop.Variant{{ID: "old-v", Price: 10000, Stock: 0}}},
			{ID: "coat", Slug: "coat", Name: "Coat", Active: true, Tags: []string{"تخفیف"}, Variants: []shop.Variant{{ID: "coat-m", Size: "M", Color: "#111111", ColorName: "مشکی", Price: 20000, Stock: 2, OldPrice: 30000}}},
			{ID: "shoe", Slug: "shoe", Name: "کفش زنانه", Category: "کفش زنانه", Active: true, Variants: []shop.Variant{{ID: "shoe-s", Size: "S", Color: "#ffffff", Price: 10000, Stock: 1}}},
			{ID: "sold", Slug: "sold", Name: "Sold", Category: "کفش زنانه", Tags: []string{"تخفیف"}, Active: true, Variants: []shop.Variant{{ID: "sold-v", Price: 10000, Stock: 0}}},
			{ID: "draft", Slug: "draft", Name: "Draft", Category: "کفش زنانه", Active: false, Variants: []shop.Variant{{ID: "draft-v", Price: 10000, Stock: 2}}},
		}
		for _, p := range products {
			if err = r.SaveProduct(ctx, p); err != nil {
				return err
			}
		}
		// Backfill existing products/settings, rather than requiring re-saving.
		if err = apply("20261123000002_catalog_read_model.sql"); err != nil {
			return err
		}
		if err = apply("20261123000003_catalog_color_names.sql"); err != nil {
			return err
		}
		if err = apply("20261123000004_taxonomy.sql"); err != nil {
			return err
		}
		assertTotal := func(slug string, total int) error {
			page, err := r.CatalogCollectionPage(ctx, slug, shop.CatalogQuery{Limit: 1})
			if err != nil {
				return err
			}
			if page.Total != total || len(page.Products) != min(total, 1) || page.Products == nil {
				return fmt.Errorf("collection %s total=%d products=%d, want=%d", slug, page.Total, len(page.Products), total)
			}
			if total > 1 {
				next, err := r.CatalogCollectionPage(ctx, slug, shop.CatalogQuery{Limit: 1, Cursor: page.NextCursor})
				if err != nil || len(next.Products) != 1 || next.Products[0].ID == page.Products[0].ID {
					return fmt.Errorf("cursor did not advance collection %s: %w", slug, err)
				}
			}
			return nil
		}
		if err = assertTotal("manual", 2); err != nil {
			return err
		}
		if err = assertTotal("sale", 2); err != nil {
			return err
		}
		config, _, err := r.CatalogConfig(ctx)
		if err != nil {
			return err
		}
		raw, _ := json.Marshal(config)
		for _, secret := range []string{"private-merchant", "private-chat", "private-torob", "private-snapp", "credential", "webhookToken"} {
			if strings.Contains(string(raw), secret) {
				return errors.New("public catalog configuration leaked a secret")
			}
		}
		if len(config.Gateways) != 1 || !config.Gateways[0].Configured || config.Theme.Primary != "#00bf6f" {
			return errors.New("public configuration lost payment labels or theme defaults")
		}
		if preview, err := r.PreviewCollection(ctx, settings.Collections[1], 10); err != nil || preview.Total != 2 {
			return fmt.Errorf("automatic preview differs from persisted matcher: %w", err)
		}
		if err = r.Reserve(ctx, "shoe-s", 1); err != nil {
			return err
		}
		if err = assertTotal("sale", 1); err != nil {
			return err
		}
		if err = r.SaveUser(ctx, shop.User{ID: "buyer", Phone: "+989120000099", Role: "customer"}); err != nil {
			return err
		}
		order := shop.Order{ID: "catalog-order", UserID: "buyer", Key: "catalog-order", Status: "processing", PaymentStatus: "paid", Gateway: "zibal", CreatedAt: time.Now().UTC(), ExpiresAt: time.Now().Add(time.Hour), Quote: shop.Quote{Lines: []shop.OrderLine{{ProductID: "shoe", Quantity: 4}}}}
		if err = r.SaveOrder(ctx, order); err != nil {
			return err
		}
		popular, err := r.CatalogProductsPage(ctx, shop.CatalogQuery{Sort: "popular", Limit: 1})
		if err != nil || len(popular.Products) != 1 || popular.Products[0].ID != "shoe" {
			return errors.New("paid order did not update materialized popularity")
		}
		order.Status = "canceled"
		if err = r.SaveOrder(ctx, order); err != nil {
			return err
		}
		var score int64
		if err = db.Querier(ctx).QueryRow(ctx, "SELECT popularity FROM shop_catalog_cards WHERE product_id='shoe'").Scan(&score); err != nil || score != 0 {
			return errors.New("canceled order remained in popularity projection")
		}
		if _, err = db.Querier(ctx).Exec(ctx, "INSERT INTO shop_catalog_sales_daily(product_id,sold_on,quantity) VALUES('shoe',(CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date-91,99)"); err != nil {
			return err
		}
		if _, err = db.Querier(ctx).Exec(ctx, "UPDATE shop_catalog_cards SET popularity=99 WHERE product_id='shoe'"); err != nil {
			return err
		}
		if err = r.RefreshCatalogPopularity(ctx); err != nil {
			return err
		}
		if err = db.Querier(ctx).QueryRow(ctx, "SELECT popularity FROM shop_catalog_cards WHERE product_id='shoe'").Scan(&score); err != nil || score != 0 {
			return errors.New("daily sales aging left expired popularity")
		}
		live, revision, err := r.CatalogLiveCards(ctx, []string{"shoe", "draft"})
		if err != nil || len(live) != 1 || live["shoe"].Variants[0].Stock != 0 || revision == 0 {
			return errors.New("live projection ignored committed stock or exposed draft")
		}
		if err = r.Release(ctx, "shoe-s", 1); err != nil {
			return err
		}
		if err = assertTotal("sale", 2); err != nil {
			return err
		}
		// Direct variant changes and removed variant JSON are also covered.
		if _, err = db.Querier(ctx).Exec(ctx, "UPDATE shop_variants SET stock=5 WHERE id='sold-v'"); err != nil {
			return err
		}
		if err = assertTotal("sale", 3); err != nil {
			return err
		}
		if _, err = db.Querier(ctx).Exec(ctx, "UPDATE shop_products SET data=jsonb_set(data,'{variants}','[]'::jsonb) WHERE id='sold'"); err != nil {
			return err
		}
		if err = assertTotal("sale", 2); err != nil {
			return err
		}
		settings.Collections[1].Rule.Match = "all"
		if err = r.SaveSettings(ctx, settings); err != nil {
			return err
		}
		if err = assertTotal("sale", 0); err != nil {
			return err
		}
		settings.Collections[1].Rule = shop.CollectionRule{Tags: []string{"تخفیف"}, Match: "all"}
		if err = r.SaveSettings(ctx, settings); err != nil {
			return err
		}
		if err = assertTotal("sale", 1); err != nil {
			return err
		}
		// Query filters are parameterized; punctuation is data, never SQL.
		page, err := r.CatalogProductsPage(ctx, shop.CatalogQuery{Tag: "تخفیف", Available: true, Discounted: true, Size: "M", Sort: "price-asc"})
		if err != nil || page.Total != 1 || page.Products[0].ID != "coat" {
			return fmt.Errorf("filtered catalog wrong: %w", err)
		}
		if page, err = r.CatalogProductsPage(ctx, shop.CatalogQuery{Category: "' OR true --"}); err != nil || page.Total != 0 {
			return errors.New("category input affected SQL structure")
		}
		facets, _, err := r.CatalogFacets(ctx)
		if err != nil || !slices.Contains(facets.Tags, "تخفیف") || !slices.Contains(facets.Sizes, "M") {
			return fmt.Errorf("missing catalog facets: %w", err)
		}
		if !slices.Contains(facets.Colors, "مشکی") || !slices.Contains(facets.Colors, "#ffffff") || slices.Contains(facets.Colors, "#111111") || slices.Contains(facets.Sizes, "m") {
			return errors.New("facets lost human color labels or original size casing")
		}
		for _, color := range []string{"مشکی", "#111111"} {
			filtered, err := r.CatalogProductsPage(ctx, shop.CatalogQuery{Color: color, Size: "m"})
			if err != nil || filtered.Total != 1 || filtered.Products[0].ID != "coat" {
				return fmt.Errorf("color name/hex filter mismatch for %s: %w", color, err)
			}
			collection, err := r.CatalogCollectionPage(ctx, "sale", shop.CatalogQuery{Color: color})
			if err != nil || collection.Total != 1 || collection.Products[0].ID != "coat" {
				return fmt.Errorf("collection color filter mismatch for %s: %w", color, err)
			}
		}
		// Product existence validation is independent of the legacy 500-row list.
		if _, err = db.Querier(ctx).Exec(ctx, `INSERT INTO shop_products(id,slug,data,updated_at) SELECT 'aaa-'||n::text,'aaa-'||n::text,jsonb_build_object('id','aaa-'||n::text,'slug','aaa-'||n::text,'active',true),now()+interval '1 hour' FROM generate_series(1,501) n`); err != nil {
			return err
		}
		if err = r.ValidateCollectionProducts(ctx, []string{"old", "coat"}); err != nil {
			return err
		}
		if err = r.ValidateCollectionProducts(ctx, []string{"old", "unknown"}); !errors.Is(err, shop.ErrInvalid) {
			return errors.New("invalid manual member accepted")
		}
		// One event coalesces hundreds of writes, with generation-safe leases.
		oldEvent, err := r.ClaimCatalogEvent(ctx)
		if err != nil {
			return err
		}
		if _, err = r.ClaimCatalogEvent(ctx); !errors.Is(err, shop.ErrNotFound) {
			return errors.New("two workers claimed the same unexpired event")
		}
		if err = r.Reserve(ctx, "coat-m", 1); err != nil {
			return err
		}
		if err = r.CompleteCatalogEvent(ctx, oldEvent); err != nil {
			return err
		}
		event, err := r.ClaimCatalogEvent(ctx)
		if err != nil || event.Revision <= oldEvent.Revision {
			return errors.New("new generation was lost during event completion")
		}
		if err = r.CompleteCatalogEvent(ctx, oldEvent); err != nil {
			return err
		}
		if _, err = r.ClaimCatalogEvent(ctx); !errors.Is(err, shop.ErrNotFound) {
			return errors.New("stale worker released current worker lease")
		}
		if _, err = db.Querier(ctx).Exec(ctx, "UPDATE shop_catalog_outbox SET leased_until=clock_timestamp()-interval '1 second'"); err != nil {
			return err
		}
		recovered, err := r.ClaimCatalogEvent(ctx)
		if err != nil || recovered.Lease == event.Lease || recovered.Revision != event.Revision {
			return errors.New("expired event lease was not recoverable")
		}
		if err = r.CompleteCatalogEvent(ctx, event); err != nil {
			return err
		}
		if err = r.CompleteCatalogEvent(ctx, recovered); err != nil {
			return err
		}
		if _, err = r.ClaimCatalogEvent(ctx); !errors.Is(err, shop.ErrNotFound) {
			return errors.New("completed event remained queued")
		}
		settings.Modules["collections"] = false
		if err = r.SaveSettings(ctx, settings); err != nil {
			return err
		}
		if summaries, _, err := r.CatalogCollections(ctx); err != nil || len(summaries) != 0 || summaries == nil {
			return errors.New("disabled collections remained publicly visible")
		}
		// Source writes, membership and pending invalidation all roll back together.
		before, err := r.CatalogRevision(ctx)
		if err != nil {
			return err
		}
		if _, err = db.Querier(ctx).Exec(ctx, "SAVEPOINT catalog_rollback_check"); err != nil {
			return err
		}
		if err = r.Reserve(ctx, "coat-m", 1); err != nil {
			return err
		}
		if _, err = db.Querier(ctx).Exec(ctx, "ROLLBACK TO SAVEPOINT catalog_rollback_check"); err != nil {
			return err
		}
		after, err := r.CatalogRevision(ctx)
		if err != nil || after != before {
			return errors.New("rolled-back source write changed projection revision")
		}
		live, _, err = r.CatalogLiveCards(ctx, []string{"coat"})
		if err != nil || live["coat"].Variants[0].Stock != 1 {
			return errors.New("rolled-back reservation changed live card")
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}

func TestCatalogProjectionConcurrentProductAndReserve(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := kitpg.Connect(ctx, kitpg.Config{URL: os.Getenv("DATABASE_URL"), MaxConns: 4, PreparedStatements: true})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	schema := "storefront_catalog_concurrent_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	defer func() {
		cleanup, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		if _, err := db.Querier(cleanup).Exec(cleanup, "DROP SCHEMA IF EXISTS "+pgx.Identifier{schema}.Sanitize()+" CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	setSchema := func(ctx context.Context) error {
		_, err := db.Querier(ctx).Exec(ctx, "SET LOCAL search_path TO "+pgx.Identifier{schema}.Sanitize())
		return err
	}
	r := &store.Store{DB: db, Secret: []byte(strings.Repeat("l", 32))}
	p := shop.Product{ID: "concurrent", Slug: "concurrent", Name: "Concurrent", Active: true, Tags: []string{"sale"}, Variants: []shop.Variant{{ID: "concurrent-v", Price: 10000, Stock: 10}}}
	err = db.WithTx(ctx, func(ctx context.Context) error {
		if _, err := db.Querier(ctx).Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize()); err != nil {
			return err
		}
		if err := setSchema(ctx); err != nil {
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
		if err = r.SaveSettings(ctx, shop.Settings{Revision: 1, Modules: map[string]bool{"collections": true}, Collections: []shop.Collection{{ID: "sale", Slug: "sale", Name: "Sale", Active: true, Mode: "automatic", Rule: shop.CollectionRule{Tags: []string{"sale"}, Match: "all"}}}}); err != nil {
			return err
		}
		return r.SaveProduct(ctx, p)
	})
	if err != nil {
		t.Fatal(err)
	}
	productLocked, reserveStarted := make(chan struct{}), make(chan struct{})
	results := make(chan error, 2)
	go func() {
		results <- db.WithTx(ctx, func(ctx context.Context) error {
			if err := setSchema(ctx); err != nil {
				return err
			}
			// Establish SaveProduct's product -> variants order. A competing
			// reserve must wait before taking the variant row lock.
			if _, err := db.Querier(ctx).Exec(ctx, "UPDATE shop_products SET data=jsonb_set(data,'{name}','\"Editing\"'::jsonb) WHERE id='concurrent'"); err != nil {
				return err
			}
			close(productLocked)
			<-reserveStarted
			time.Sleep(30 * time.Millisecond)
			return r.SaveProduct(ctx, p)
		})
	}()
	go func() {
		<-productLocked
		results <- db.WithTx(ctx, func(ctx context.Context) error {
			if err := setSchema(ctx); err != nil {
				return err
			}
			close(reserveStarted)
			return r.Reserve(ctx, "concurrent-v", 1)
		})
	}()
	for range 2 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	err = db.WithTx(ctx, func(ctx context.Context) error {
		if err := setSchema(ctx); err != nil {
			return err
		}
		cards, _, err := r.CatalogLiveCards(ctx, []string{"concurrent"})
		if err != nil || cards["concurrent"].Variants[0].Stock != 9 {
			return errors.New("concurrent product save lost reservation")
		}
		page, err := r.CatalogCollectionPage(ctx, "sale", shop.CatalogQuery{})
		if err != nil || page.Total != 1 || page.Products[0].Variants[0].Stock != 9 {
			return errors.New("concurrent projection disagreed with stock")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
