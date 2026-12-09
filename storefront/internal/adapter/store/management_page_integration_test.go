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

func TestManagementPagesBeyond500FiltersAndLiveStock(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db, err := kitpg.Connect(ctx, kitpg.Config{URL: os.Getenv("DATABASE_URL"), MaxConns: 2, PreparedStatements: true})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rollback := errors.New("rollback management page fixtures")
	err = db.WithTx(ctx, func(ctx context.Context) error {
		schema := "storefront_pages_" + strings.ReplaceAll(uuid.NewString(), "-", "")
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
			if _, err := db.Querier(ctx).Exec(ctx, strings.Split(string(body), "-- +goose Down")[0], pgx.QueryExecModeSimpleProtocol); err != nil {
				return fmt.Errorf("%s: %w", file, err)
			}
		}
		r := &store.Store{DB: db, Secret: []byte(strings.Repeat("p", 32))}
		if _, err := db.Querier(ctx).Exec(ctx, `INSERT INTO shop_products(id,slug,data)
		 SELECT 'page-product-'||n,'page-product-'||n,jsonb_build_object('id','page-product-'||n,'slug','page-product-'||n,'name','Product '||n,'category','پوشاک','brandId',NULL,'active',n%2=0,'variants',jsonb_build_array(jsonb_build_object('id','page-variant-'||n,'sku','SKU-'||n,'price',10000+n*10,'stock',5)))
		 FROM generate_series(0,519) n`); err != nil {
			return err
		}
		if _, err := db.Querier(ctx).Exec(ctx, `INSERT INTO shop_variants(id,product_id,price,stock) SELECT 'page-variant-'||n,'page-product-'||n,10000+n*10,CASE WHEN n%4=0 THEN 0 ELSE 5 END FROM generate_series(0,519) n`); err != nil {
			return err
		}
		for status, want := range map[string]int{"": 520, "active": 260, "draft": 260, "out": 130} {
			page, err := r.ManagementProductsPage(ctx, shop.ManagementQuery{Status: status, Page: 1, Limit: 25})
			if err != nil || page.Total != want || len(page.Products) != 25 || !page.HasMore {
				return fmt.Errorf("product page %s: %+v %w", status, page, err)
			}
		}
		page, err := r.ManagementProductsPage(ctx, shop.ManagementQuery{Page: 21, Limit: 25})
		if err != nil || page.Total != 520 || len(page.Products) != 20 || page.HasMore {
			return errors.New("product pagination retained 500 product cap")
		}
		if err := r.Reserve(ctx, "page-variant-519", 5); err != nil {
			return err
		}
		page, err = r.ManagementProductsPage(ctx, shop.ManagementQuery{Q: "sku-519"})
		if err != nil || page.Total != 1 || len(page.Products) != 1 || page.Products[0].Variants[0].Stock != 0 || page.Products[0].Variants[0].Price != 15190 {
			return errors.New("scoped SKU page did not overlay authoritative live variants")
		}
		page, err = r.ManagementProductsPage(ctx, shop.ManagementQuery{Q: "SKU-۵۱۹"})
		if err != nil || page.Total != 1 || page.Products[0].ID != "page-product-519" {
			return errors.New("Persian digits did not resolve Latin SKU")
		}
		page, err = r.ManagementProductsPage(ctx, shop.ManagementQuery{Q: "%"})
		if err != nil || page.Total != 0 || page.Products == nil {
			return errors.New("search wildcard was not literal or empty products null")
		}
		if _, err := db.Querier(ctx).Exec(ctx, `INSERT INTO shop_users(id,phone,role) VALUES('page-buyer','+989120000555','customer')`); err != nil {
			return err
		}
		if _, err := db.Querier(ctx).Exec(ctx, `INSERT INTO shop_orders(id,user_id,request_key,status,payment_status,gateway,total,data,created_at,expires_at)
		 SELECT 'page-order-'||n,'page-buyer','page-order-'||n,CASE WHEN n%2=0 THEN 'processing' ELSE 'shipped' END,CASE WHEN n%4=0 THEN 'pending' ELSE 'paid' END,'demo',10000,
		 jsonb_build_object('id','page-order-'||n,'userId','page-buyer','paymentStatus',CASE WHEN n%4=0 THEN 'pending' ELSE 'paid' END,'status',CASE WHEN n%2=0 THEN 'processing' ELSE 'shipped' END,'address',jsonb_build_object('name','خریدار '||n,'phone','+989120000555'),'quote',jsonb_build_object('lines','[]'::jsonb,'total',10000)),now()-n*interval '1 minute',now()+interval '1 hour' FROM generate_series(0,719) n`); err != nil {
			return err
		}
		for status, want := range map[string]int{"": 540, "processing": 180, "shipped": 360, "awaiting_payment": 0} {
			orders, err := r.ManagementOrdersPage(ctx, shop.ManagementQuery{Status: status, Limit: 25})
			if err != nil || orders.Total != want || orders.Orders == nil || len(orders.Orders) != min(want, 25) {
				return fmt.Errorf("order page %s: %+v %w", status, orders, err)
			}
		}
		orders, err := r.ManagementOrdersPage(ctx, shop.ManagementQuery{Page: 22, Limit: 25})
		if err != nil || orders.Total != 540 || len(orders.Orders) != 15 || orders.HasMore {
			return errors.New("order pagination retained 500 cap")
		}
		orders, err = r.ManagementOrdersPage(ctx, shop.ManagementQuery{Q: "page-order-519"})
		if err != nil || orders.Total != 1 || orders.Orders[0].ID != "page-order-519" || orders.Orders[0].Status != "shipped" || orders.Orders[0].PaymentStatus != "paid" {
			return errors.New("order search or authoritative status overlay failed")
		}
		for _, phone := range []string{"۰۹۱۲۰۰۰۰۵۵۵", "09120000555", "۰۹۱۲", "0912", "٠٩١٢"} {
			orders, err = r.ManagementOrdersPage(ctx, shop.ManagementQuery{Q: phone})
			if err != nil || orders.Total != 540 {
				return fmt.Errorf("localized phone search %s returned %d orders: %w", phone, orders.Total, err)
			}
		}
		orders, err = r.ManagementOrdersPage(ctx, shop.ManagementQuery{Payment: "unpaid", Page: 8, Limit: 25})
		if err != nil || orders.Total != 180 || len(orders.Orders) != 5 || orders.HasMore {
			return fmt.Errorf("unpaid pagination did not separate payment groups: %+v %w", orders, err)
		}
		for _, order := range orders.Orders {
			if order.PaymentStatus != "pending" {
				return errors.New("paid order leaked into unpaid page")
			}
		}
		for _, fixture := range []struct{ id, status, payment string }{
			{"awaiting", "awaiting_payment", "pending"},
			{"review", "payment_review", "pending"},
			{"failed", "payment_failed", "failed"},
			{"expired", "expired", "pending"},
			{"canceled-unpaid", "canceled", "canceled"},
			{"canceled-paid", "canceled", "paid"},
			{"refunded", "canceled", "refunded"},
		} {
			order := shop.Order{ID: fixture.id, UserID: "page-buyer", Key: fixture.id, Status: fixture.status, PaymentStatus: fixture.payment, Gateway: "demo", CreatedAt: time.Now().UTC(), ExpiresAt: time.Now().Add(time.Hour), Quote: shop.Quote{Lines: []shop.OrderLine{}, Total: 10000}}
			if err := r.SaveOrder(ctx, order); err != nil {
				return err
			}
		}
		for _, payment := range []string{"", "unpaid"} {
			orders, err = r.ManagementOrdersPage(ctx, shop.ManagementQuery{Payment: payment, Status: "canceled"})
			want := 2
			if payment == "unpaid" {
				want = 1
			}
			if err != nil || orders.Total != want {
				return fmt.Errorf("canceled/refunded history payment %q: %+v %w", payment, orders, err)
			}
		}
		orders, err = r.ManagementOrdersPage(ctx, shop.ManagementQuery{Q: "page-order-0"})
		if err != nil || orders.Total != 0 {
			return errors.New("ordinary search exposed unpaid order")
		}
		orders, err = r.ManagementOrdersPage(ctx, shop.ManagementQuery{Q: "page-order-0", Payment: "unpaid"})
		if err != nil || orders.Total != 1 || orders.Orders[0].ID != "page-order-0" {
			return errors.New("unpaid search hid pending order")
		}
		for _, status := range []string{"awaiting_payment", "payment_review", "payment_failed", "expired", "canceled"} {
			orders, err = r.ManagementOrdersPage(ctx, shop.ManagementQuery{Payment: "unpaid", Status: status})
			if err != nil || orders.Total != 1 {
				return fmt.Errorf("unpaid status %s: %+v %w", status, orders, err)
			}
		}
		for name, load := range map[string]func() ([]shop.Order, error){
			"seller":            func() ([]shop.Order, error) { return r.Orders(ctx, "") },
			"customer":          func() ([]shop.Order, error) { return r.Orders(ctx, "page-buyer") },
			"customer page":     func() ([]shop.Order, error) { return r.CustomerOrderPage(ctx, "page-buyer", 0, 1000) },
			"customer filtered": func() ([]shop.Order, error) { return r.CustomerFilteredOrderPage(ctx, "page-buyer", 0, 1000, "all") },
		} {
			orders, err := load()
			if err != nil || len(orders) == 0 {
				return fmt.Errorf("%s order list failed: %w", name, err)
			}
			seenRefund := false
			for _, order := range orders {
				if order.PaymentStatus != "paid" && order.PaymentStatus != "refunded" {
					return fmt.Errorf("%s exposed unpaid order %s", name, order.ID)
				}
				seenRefund = seenRefund || order.ID == "refunded"
			}
			if !seenRefund {
				return fmt.Errorf("%s hid refunded order", name)
			}
		}
		summary, err := r.CustomerSummary(ctx, "page-buyer")
		if err != nil || summary.Total != 542 || summary.Processing != 540 {
			return fmt.Errorf("customer summary includes unpaid orders: %+v %w", summary, err)
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}
