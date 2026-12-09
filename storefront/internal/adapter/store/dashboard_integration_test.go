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
	"time"

	kitpg "github.com/PouryDev/server-infrastructure/gokit/postgres"
	"github.com/PouryDev/storefront/internal/adapter/store"
	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/PouryDev/storefront/migrations"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestDashboardRealPostgresZeroFilledPeriodsRevenueAndOperationalCounts(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	db, err := kitpg.Connect(ctx, kitpg.Config{URL: os.Getenv("DATABASE_URL"), MaxConns: 2, PreparedStatements: true})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rollback := errors.New("rollback dashboard fixtures")
	err = db.WithTx(ctx, func(ctx context.Context) error {
		schema := "storefront_dashboard_" + strings.ReplaceAll(uuid.NewString(), "-", "")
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
				return fmt.Errorf("migration %s: %w", file, err)
			}
		}
		repo := &store.Store{DB: db, Secret: []byte(strings.Repeat("d", 32))}
		if err := repo.SaveUser(ctx, shop.User{ID: "buyer", Phone: "+989120000177", Role: "customer"}); err != nil {
			return err
		}
		for _, p := range []shop.Product{
			{ID: "coat", Slug: "coat", Name: "Coat", Category: "Clothing", Active: true, Variants: []shop.Variant{{ID: "coat-v", Price: 10000, Stock: 2}}},
			{ID: "sold", Slug: "sold", Name: "Sold", Active: true, Variants: []shop.Variant{{ID: "sold-v", Price: 10000, Stock: 0}}},
			{ID: "draft", Slug: "draft", Name: "Draft", Active: false, Variants: []shop.Variant{{ID: "draft-v", Price: 10000, Stock: 1}}},
		} {
			if err := repo.SaveProduct(ctx, p); err != nil {
				return err
			}
		}
		zone, err := time.LoadLocation("Asia/Tehran")
		if err != nil {
			return err
		}
		now := time.Now().In(zone)
		from := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, zone).AddDate(0, 0, -6)
		period := shop.DashboardPeriod{From: from, To: now, PreviousFrom: from.AddDate(0, 0, -7), PreviousTo: now.AddDate(0, 0, -7)}
		for _, fixture := range []struct {
			id, status, payment string
			total, quantity     int64
			created             time.Time
		}{
			{"paid", "processing", "paid", 20000, 2, now.Add(-time.Minute)},
			{"complete", "completed", "paid", 10001, 1, now.Add(-time.Minute)},
			{"canceled", "canceled", "paid", 99999, 5, now.Add(-time.Minute)},
			{"unpaid", "awaiting_payment", "pending", 10000, 1, now.Add(-time.Minute)},
			{"refunded", "canceled", "refunded", 99999, 5, now.Add(-time.Minute)},
			{"failed", "payment_failed", "failed", 10000, 1, now.Add(-time.Minute)},
			{"previous", "completed", "paid", 10000, 1, period.PreviousTo.Add(-time.Minute)},
		} {
			o := shop.Order{ID: fixture.id, UserID: "buyer", Key: fixture.id, Status: fixture.status, PaymentStatus: fixture.payment, Gateway: "demo", Quote: shop.Quote{Lines: []shop.OrderLine{{ProductID: "coat", VariantID: "coat-v", Name: "Coat", Price: 10000, Quantity: int(fixture.quantity)}}, Total: fixture.total}, CreatedAt: fixture.created, ExpiresAt: now.Add(time.Hour)}
			if err := repo.SaveOrder(ctx, o); err != nil {
				return err
			}
		}
		for _, event := range []struct{ kind, session string }{{"page_view", "same"}, {"page_view", "same"}, {"add_to_cart", "same"}, {"begin_checkout", "same"}} {
			if _, err := db.Querier(ctx).Exec(ctx, "INSERT INTO shop_events(kind,session,created_at) VALUES($1,$2,$3)", event.kind, event.session, now.Add(-time.Minute)); err != nil {
				return err
			}
		}
		if _, err := db.Querier(ctx).Exec(ctx, `INSERT INTO shop_returns(id,order_id,user_id,data) VALUES('return','complete','buyer','{"status":"requested"}')`); err != nil {
			return err
		}
		out, err := repo.Dashboard(ctx, period, true)
		if err != nil {
			return err
		}
		if out.Current == nil || out.Current.Paid != 2 || out.Current.Unpaid != 2 || out.Current.Revenue != 30001 || out.Current.Orders != 6 || out.Current.AOV != 15000 || out.Current.Conversion != 33.33 || out.Current.Visitors != 1 || out.Current.Views != 2 || out.Current.Adds != 1 || out.Current.Checkouts != 1 {
			return fmt.Errorf("incorrect metrics: %+v", out.Current)
		}
		if out.Previous == nil || out.Previous.Revenue != 10000 || len(out.Daily) != 7 || out.Daily[0].Date != from.Format("2006-01-02") || out.Daily[6].Date != now.Format("2006-01-02") {
			return fmt.Errorf("incorrect periods: %+v %+v", out.Previous, out.Daily)
		}
		var revenue int64
		var unpaid int64
		zeroDays := 0
		for _, day := range out.Daily {
			revenue += day.Revenue
			unpaid += day.Unpaid
			if day.Revenue == 0 {
				zeroDays++
			}
		}
		if revenue != 30001 || unpaid != 2 || zeroDays < 6 || out.Operations.Processing != 1 || out.Operations.AwaitingPayment != 1 || out.Operations.ActiveProducts != 2 || out.Operations.OutOfStock != 1 || out.Operations.LowStock != 1 || out.Operations.ReturnsPending != 1 {
			return fmt.Errorf("incorrect buckets/operations: %+v", out)
		}
		if len(out.TopProducts) != 1 || out.TopProducts[0].Quantity != 3 || out.TopProducts[0].Revenue != 30000 || len(out.Gateways) != 1 || out.Gateways[0].Revenue != 30001 {
			return fmt.Errorf("incorrect paid product attribution: %+v", out)
		}
		disabled, err := repo.Dashboard(ctx, period, false)
		if err != nil || disabled.Current != nil || disabled.Previous != nil || len(disabled.Daily) != 0 || len(disabled.TopProducts) != 0 || disabled.Operations.Processing != 1 {
			return fmt.Errorf("disabled analytics leaked metrics or hid operations: %+v %v", disabled, err)
		}
		orders, err := repo.CustomerFilteredOrderPage(ctx, "buyer", 0, 26, "processing")
		if err != nil || len(orders) != 1 || orders[0].ID != "paid" {
			return fmt.Errorf("customer order status filter: %+v %v", orders, err)
		}
		foreign, err := repo.CustomerFilteredOrderPage(ctx, "another-user", 0, 26, "processing")
		if err != nil || len(foreign) != 0 {
			return errors.New("customer filtered history crossed ownership")
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}
