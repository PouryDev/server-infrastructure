//go:build integration

package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	kitpg "github.com/PouryDev/server-infrastructure/gokit/postgres"
	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/PouryDev/storefront/migrations"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestCatalogPrefixSearchRealPostgres(t *testing.T) {
	db, err := kitpg.Connect(t.Context(), kitpg.Config{URL: os.Getenv("DATABASE_URL"), MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rollback := errors.New("rollback search fixtures")
	err = db.WithTx(t.Context(), func(ctx context.Context) error {
		q := db.Querier(ctx)
		schema := "search_it_" + strings.ReplaceAll(uuid.NewString(), "-", "")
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
				return fmt.Errorf("%s: %w", file, err)
			}
		}
		repo := &Store{DB: db}
		products := []shop.Product{
			{ID: "bracelet", Slug: "bracelet", Name: "دستبند کیهانی", Category: "اکسسوری", Active: true},
			{ID: "other", Slug: "other", Name: "دستبند ستاره", Category: "اکسسوری", Active: true},
			{ID: "draft", Slug: "draft", Name: "دستبند کیهانی", Category: "اکسسوری"},
			{ID: "latin", Slug: "latin", Name: "O'Reilly Gothic AB-123", Active: true},
		}
		for _, p := range products {
			p.Variants = []shop.Variant{{ID: p.ID + "-v", Price: 20000, Stock: 2}}
			if err := repo.SaveProduct(ctx, p); err != nil {
				return err
			}
		}
		settings := shop.Settings{Revision: 1, Modules: map[string]bool{"collections": true}, Collections: []shop.Collection{{ID: "picks", Slug: "picks", Name: "Picks", Active: true, ProductIDs: []string{"bracelet", "other", "draft"}}}}
		if err := repo.SaveSettings(ctx, settings); err != nil {
			return err
		}
		for _, tc := range []struct {
			search string
			want   []string
		}{
			{"د", []string{"bracelet", "other"}},
			{"دستب", []string{"bracelet", "other"}},
			{"دستبند", []string{"bracelet", "other"}},
			{"دستب کیها", []string{"bracelet"}},
			{"كيها دستب", []string{"bracelet"}},
			{"دستب\u200cکیها", []string{"bracelet"}},
			{"  دستب  کیها  ", []string{"bracelet"}},
			{"دستب گاث", nil},
			{"Goth", []string{"latin"}},
			{"O'Reil", []string{"latin"}},
			{"AB-12", []string{"latin"}},
			{"دستب:* | ستا", []string{"other"}},
			{"' OR true --", nil},
			{`' & | ! :* () \"`, nil},
			{"\u200c", nil},
		} {
			page, err := repo.CatalogProductsPage(ctx, shop.CatalogQuery{Search: tc.search, Limit: 100})
			if err != nil {
				return fmt.Errorf("search %q: %w", tc.search, err)
			}
			ids := []string{}
			for _, p := range page.Products {
				ids = append(ids, p.ID)
			}
			slices.Sort(ids)
			if page.Total != len(tc.want) || !slices.Equal(ids, tc.want) {
				return fmt.Errorf("search %q: got %v total=%d, want %v", tc.search, ids, page.Total, tc.want)
			}
		}
		first, err := repo.CatalogProductsPage(ctx, shop.CatalogQuery{Search: "دستب", Category: "اکسسوری", Available: true, Limit: 1})
		if err != nil || first.Total != 2 || len(first.Products) != 1 || first.NextCursor == "" {
			return fmt.Errorf("filtered prefix pagination: %+v, %w", first, err)
		}
		next, err := repo.CatalogProductsPage(ctx, shop.CatalogQuery{Search: "دستب", Category: "اکسسوری", Available: true, Limit: 1, Cursor: first.NextCursor})
		if err != nil || next.Total != 2 || len(next.Products) != 1 || next.Products[0].ID == first.Products[0].ID || next.NextCursor != "" {
			return fmt.Errorf("prefix second page: %+v, %w", next, err)
		}
		collection, err := repo.CatalogCollectionPage(ctx, "picks", shop.CatalogQuery{Search: "کیها دستب", Limit: 10})
		if err != nil || collection.Total != 1 || len(collection.Products) != 1 || collection.Products[0].ID != "bracelet" {
			return fmt.Errorf("collection prefix search: %+v, %w", collection, err)
		}
		// The exact production predicate must still be eligible for the existing
		// partial GIN index. Small fixtures otherwise favor a sequential scan.
		if _, err := q.Exec(ctx, "SET LOCAL enable_seqscan=off"); err != nil {
			return err
		}
		args := []any{}
		where, _, err := catalogFilters(shop.CatalogQuery{Search: "دستب کیها"}, &args)
		if err != nil {
			return err
		}
		rows, err := q.Query(ctx, "EXPLAIN (FORMAT JSON) SELECT card.product_id FROM shop_catalog_cards card WHERE "+where, args...)
		if err != nil {
			return err
		}
		var plan string
		for rows.Next() {
			if err := rows.Scan(&plan); err != nil {
				rows.Close()
				return err
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if !strings.Contains(plan, "shop_catalog_cards_search") {
			return fmt.Errorf("prefix search cannot use the search index: %s", plan)
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}
