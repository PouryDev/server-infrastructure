//go:build integration

package store_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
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
	"golang.org/x/crypto/bcrypt"
)

func TestLegacyLoginAndHistoricalOrdersRealPostgres(t *testing.T) {
	ctx := t.Context()
	db, err := kitpg.Connect(ctx, kitpg.Config{URL: os.Getenv("DATABASE_URL"), MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rollback := errors.New("rollback legacy fixtures")
	err = db.WithTx(ctx, func(ctx context.Context) error {
		schema := "legacy_it_" + strings.ReplaceAll(uuid.NewString(), "-", "")
		q := db.Querier(ctx)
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
		r := &store.Store{DB: db, Secret: []byte(strings.Repeat("s", 32))}
		hash, err := bcrypt.GenerateFromPassword([]byte("old123"), bcrypt.MinCost)
		if err != nil {
			return err
		}
		u := shop.User{ID: "legacy-user", Phone: "+989121234567", Role: "customer", PasswordHash: "$2y$" + string(hash)[4:]}
		if err = r.SaveUser(ctx, u); err != nil {
			return err
		}
		if _, err = q.Exec(ctx, "INSERT INTO shop_login_aliases(alias,user_id) VALUES('@old-user',$1)", u.ID); err != nil {
			return err
		}
		auth, err := identity.New(r, nil, strings.Repeat("s", 32), false)
		if err != nil {
			return err
		}
		if _, _, _, err = auth.Authenticate(ctx, "@old-user", "old123", "", "ip"); err != nil {
			return err
		}
		upgraded, err := r.User(ctx, u.ID)
		if err != nil {
			return err
		}
		if !strings.HasPrefix(upgraded.PasswordHash, "$argon2id$") {
			return errors.New("bcrypt login did not persist an Argon2id hash")
		}
		if err = r.UpgradePasswordHash(ctx, u.ID, u.PasswordHash, "bad-replacement"); !errors.Is(err, shop.ErrConflict) {
			return errors.New("password upgrade overwrote concurrent credentials")
		}
		if err = r.SaveSettings(ctx, shop.Settings{Revision: 1, Name: "Legacy test", Modules: map[string]bool{}}); err != nil {
			return err
		}
		if err = r.SaveProduct(ctx, shop.Product{ID: "p", Slug: "p", Name: "Product", Active: true, Variants: []shop.Variant{{ID: "v", Price: 100000, Stock: 7}}}); err != nil {
			return err
		}
		o := shop.Order{ID: "old-order", UserID: u.ID, Phone: u.Phone, Status: "awaiting_payment", PaymentStatus: "pending", Gateway: "legacy", LegacySource: "iliywstore", CreatedAt: time.Now().Add(-time.Hour), ExpiresAt: time.Now().Add(-time.Minute), Key: "old-order", Quote: shop.Quote{Lines: []shop.OrderLine{{ProductID: "p", VariantID: "v", Quantity: 2, Price: 100000}}, Total: 200000}}
		if err = r.SaveOrder(ctx, o); err != nil {
			return err
		}
		expired, err := r.Expired(ctx, time.Now())
		if err != nil {
			return err
		}
		if len(expired) != 0 {
			return errors.New("historical unpaid order entered stock release worker")
		}
		app := commerce.New(r, payments.New(true, "http://test.localhost"), "http://test.localhost")
		if err = app.CancelOrder(ctx, u, o.ID); err == nil {
			return errors.New("historical cancellation was allowed to change current stock")
		}
		p, err := r.Product(ctx, "p")
		if err != nil {
			return err
		}
		if p.Variants[0].Stock != 7 {
			return errors.New("historical order changed imported stock")
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}
