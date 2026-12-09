//go:build integration

package store_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"reflect"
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

func TestRealPostgresCatalogRanking(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db, err := kitpg.Connect(ctx, kitpg.Config{URL: os.Getenv("DATABASE_URL"), MaxConns: 2, PreparedStatements: true})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rollback := errors.New("rollback ranking fixtures")
	err = db.WithTx(ctx, func(ctx context.Context) error {
		schema := "storefront_ranking_" + strings.ReplaceAll(uuid.NewString(), "-", "")
		if _, err := db.Querier(ctx).Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize()); err != nil {
			return err
		}
		if _, err := db.Querier(ctx).Exec(ctx, "SELECT set_config('search_path',$1,true)", schema); err != nil {
			return err
		}
		files, err := fs.Glob(migrations.FS, "*.sql")
		if err != nil {
			return err
		}
		for _, file := range files {
			raw, err := migrations.FS.ReadFile(file)
			if err != nil {
				return err
			}
			if _, err = db.Querier(ctx).Exec(ctx, strings.Split(string(raw), "-- +goose Down")[0], pgx.QueryExecModeSimpleProtocol); err != nil {
				return err
			}
		}
		repo := &store.Store{DB: db, Secret: []byte(strings.Repeat("r", 32))}
		if err = repo.SaveUser(ctx, shop.User{ID: "rank-customer", Phone: "+989121234567", Role: "customer"}); err != nil {
			return err
		}
		for _, id := range []string{"rank-a", "rank-b", "tie-a", "tie-b", "inactive"} {
			p := shop.Product{ID: id, Slug: id, Name: id, Active: id != "inactive", Variants: []shop.Variant{{ID: id + "-variant", Price: 10000, Stock: 100}}}
			if err = repo.SaveProduct(ctx, p); err != nil {
				return err
			}
		}
		now := time.Now().UTC()
		cases := []struct {
			id, status, payment string
			age                 int
			lines               []shop.OrderLine
		}{
			{"first", "completed", "paid", 1, []shop.OrderLine{{ProductID: "rank-a", Quantity: 2}, {ProductID: "rank-b", Quantity: 1}}},
			{"second", "processing", "paid", 2, []shop.OrderLine{{ProductID: "rank-b", Quantity: 4}, {ProductID: "tie-b", Quantity: 1}, {ProductID: "tie-a", Quantity: 1}}},
			{"pending", "awaiting_payment", "pending", 1, []shop.OrderLine{{ProductID: "rank-a", Quantity: 100}}},
			{"old", "completed", "paid", 91, []shop.OrderLine{{ProductID: "rank-a", Quantity: 100}}},
			{"canceled", "canceled", "paid", 1, []shop.OrderLine{{ProductID: "rank-a", Quantity: 100}}},
			{"inactive", "completed", "paid", 1, []shop.OrderLine{{ProductID: "inactive", Quantity: 100}, {ProductID: "missing-product", Quantity: 100}}},
		}
		for _, c := range cases {
			o := shop.Order{ID: c.id, UserID: "rank-customer", Key: c.id, Status: c.status, PaymentStatus: c.payment, Gateway: "demo", Quote: shop.Quote{Lines: c.lines, Total: 10000}, CreatedAt: now.AddDate(0, 0, -c.age), ExpiresAt: now.Add(time.Hour)}
			if err = repo.SaveOrder(ctx, o); err != nil {
				return err
			}
		}
		got, err := repo.CatalogRanking(ctx)
		if err != nil {
			return err
		}
		if want := []string{"rank-b", "rank-a", "tie-a", "tie-b"}; !reflect.DeepEqual(got, want) {
			t.Errorf("ranking=%v, want=%v", got, want)
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}
