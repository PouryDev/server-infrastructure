//go:build integration

package store_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	kitpg "github.com/PouryDev/server-infrastructure/gokit/postgres"
	"github.com/PouryDev/storefront/internal/adapter/store"
	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/PouryDev/storefront/internal/usecase/commerce"
	"github.com/PouryDev/storefront/migrations"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestWishlistPostgresPersistenceAndOwnership(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db, err := kitpg.Connect(ctx, kitpg.Config{URL: os.Getenv("DATABASE_URL"), MaxConns: 2, PreparedStatements: true})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rollback := errors.New("rollback wishlist fixtures")
	err = db.WithTx(ctx, func(ctx context.Context) error {
		schema := "storefront_wishlist_" + strings.ReplaceAll(uuid.NewString(), "-", "")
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
		r := &store.Store{DB: db, Secret: []byte(strings.Repeat("w", 32))}
		for _, u := range []shop.User{{ID: "alice", Phone: "+989120000011", Role: "customer"}, {ID: "bob", Phone: "+989120000012", Role: "customer"}} {
			if err = r.SaveUser(ctx, u); err != nil {
				return err
			}
		}
		settings := shop.Settings{Revision: 1, Name: "wishlist", Modules: map[string]bool{"wishlist": true}}
		if err = r.SaveSettings(ctx, settings); err != nil {
			return err
		}
		p := shop.Product{ID: "coat", Slug: "coat", Name: "Coat", Active: true, Variants: []shop.Variant{{ID: "coat-m", Name: "M", Price: 100000, Stock: 2}}}
		if err = r.SaveProduct(ctx, p); err != nil {
			return err
		}
		app := commerce.New(r, nil, "http://wishlist.localhost")
		if _, err = app.SaveWishlist(ctx, shop.User{ID: "alice"}, []string{"coat", "coat"}); err != nil {
			return err
		}
		// Older favorites must survive growth beyond the catalog's 500-row
		// response limit. These rows deliberately sort ahead of "coat".
		if _, err = db.Querier(ctx).Exec(ctx, `INSERT INTO shop_products(id,slug,data,updated_at) SELECT 'aaa-'||n::text,'aaa-'||n::text,jsonb_build_object('id','aaa-'||n::text,'slug','aaa-'||n::text,'active',true),now()+interval '1 hour' FROM generate_series(1,501) n`); err != nil {
			return err
		}
		firstPage, err := r.Products(ctx)
		if err != nil {
			return err
		}
		if len(firstPage) != 500 || slices.ContainsFunc(firstPage, func(p shop.Product) bool { return p.ID == "coat" }) {
			return errors.New("large catalog fixture did not exercise the page limit")
		}
		// A separate repository/service object reads the persisted row, as a
		// second signed-in device would. The shared transaction is rolled back.
		second := commerce.New(&store.Store{DB: db, Secret: r.Secret}, nil, "http://wishlist.localhost")
		if ids, err := second.Wishlist(ctx, shop.User{ID: "alice"}); err != nil || !slices.Equal(ids, []string{"coat"}) {
			return errors.New("wishlist did not persist across service objects")
		}
		if ids, err := second.Wishlist(ctx, shop.User{ID: "bob"}); err != nil || ids == nil || len(ids) != 0 {
			return errors.New("wishlist crossed customer ownership")
		}
		if _, err = app.SaveWishlist(ctx, shop.User{ID: "alice"}, []string{"unknown"}); !errors.Is(err, shop.ErrInvalid) {
			return errors.New("unknown product accepted")
		}
		if ids, err := r.Wishlist(ctx, "alice"); err != nil || !slices.Equal(ids, []string{"coat"}) {
			return errors.New("invalid replacement changed persisted selection")
		}
		p.Active = false
		if err = r.SaveProduct(ctx, p); err != nil {
			return err
		}
		if ids, err := app.Wishlist(ctx, shop.User{ID: "alice"}); err != nil || len(ids) != 0 {
			return errors.New("unpublished wishlist product exposed")
		}
		settings.Modules["wishlist"] = false
		if err = r.SaveSettings(ctx, settings); err != nil {
			return err
		}
		if _, err := app.SaveWishlist(ctx, shop.User{ID: "alice"}, []string{}); !errors.Is(err, shop.ErrForbidden) {
			return errors.New("disabled wishlist write accepted")
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}
