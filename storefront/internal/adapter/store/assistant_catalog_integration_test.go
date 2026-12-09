//go:build integration

package store_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"testing"

	kitpg "github.com/PouryDev/server-infrastructure/gokit/postgres"
	"github.com/PouryDev/storefront/internal/adapter/store"
	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/PouryDev/storefront/migrations"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestAssistantCatalogBeyond500UsesCurrentVariantRows(t *testing.T) {
	db, err := kitpg.Connect(t.Context(), kitpg.Config{URL: os.Getenv("DATABASE_URL"), MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rollback := errors.New("rollback assistant catalog fixtures")
	err = db.WithTx(t.Context(), func(ctx context.Context) error {
		schema := "storefront_assistant_" + strings.ReplaceAll(uuid.NewString(), "-", "")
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
		if _, err := db.Querier(ctx).Exec(ctx, `INSERT INTO shop_products(id,slug,data)
 SELECT 'assistant-product-'||lpad(n::text,4,'0'),'assistant-product-'||n,
 jsonb_build_object('id','assistant-product-'||lpad(n::text,4,'0'),'slug','assistant-product-'||n,'name','Product '||n,'active',n<505,'variants',jsonb_build_array(jsonb_build_object('id','assistant-variant-'||n,'name','Default','price',10000,'stock',999)))
 FROM generate_series(0,509) n`); err != nil {
			return err
		}
		if _, err := db.Querier(ctx).Exec(ctx, `INSERT INTO shop_variants(id,product_id,price,stock) SELECT 'assistant-variant-'||n,'assistant-product-'||lpad(n::text,4,'0'),20000+n,CASE WHEN n%2=0 THEN 0 ELSE 5 END FROM generate_series(0,509) n`); err != nil {
			return err
		}
		r := &store.Store{DB: db}
		cursor := ""
		seen := map[string]bool{}
		for pageIndex := 0; pageIndex < 10; pageIndex++ {
			products, next, err := r.AssistantCatalogPage(ctx, cursor, 100)
			if err != nil {
				return err
			}
			if len(products) > 100 {
				return errors.New("unbounded catalog page")
			}
			for _, p := range products {
				if seen[p.ID] || !p.Active || len(p.Variants) != 1 || p.Variants[0].Price < 20000 || p.Variants[0].Stock == 999 {
					return fmt.Errorf("duplicate/inactive/stale catalog product: %+v", p)
				}
				seen[p.ID] = true
			}
			if next == "" {
				break
			}
			if next == cursor {
				return errors.New("cursor did not advance")
			}
			cursor = next
		}
		if len(seen) != 505 {
			return fmt.Errorf("catalog truncated to %d products", len(seen))
		}
		_, cursor, err = r.AssistantCatalogPage(ctx, "", 100)
		if err != nil || cursor == "" {
			return fmt.Errorf("first revision cursor: %q %w", cursor, err)
		}
		if _, err = db.Querier(ctx).Exec(ctx, "UPDATE shop_variants SET stock=stock+1 WHERE id='assistant-variant-0'"); err != nil {
			return err
		}
		if _, _, err = r.AssistantCatalogPage(ctx, cursor, 100); !errors.Is(err, shop.ErrConflict) {
			return fmt.Errorf("accepted mixed revision after inventory mutation: %w", err)
		}
		if _, _, err = r.AssistantCatalogPage(ctx, "invalid-cursor", 100); !errors.Is(err, shop.ErrInvalid) {
			return fmt.Errorf("accepted invalid cursor: %w", err)
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}
