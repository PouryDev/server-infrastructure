//go:build integration

package store_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"sync"
	"sync/atomic"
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

// Each operation gets its own transaction and local search_path. The fixture
// schema is committed so separate PgBouncer connections can race against the
// same rows, without session SETs or touching another test's/store's tables.
type paidNotificationConcurrentRepo struct {
	*store.Store
	schema string
}

func (r *paidNotificationConcurrentRepo) withSchema(ctx context.Context, fn func(context.Context) error) error {
	return r.DB.WithTx(ctx, func(txctx context.Context) error {
		if _, err := r.DB.Querier(txctx).Exec(txctx, "SET LOCAL search_path TO "+pgx.Identifier{r.schema}.Sanitize()); err != nil {
			return err
		}
		return fn(txctx)
	})
}

func (r *paidNotificationConcurrentRepo) Atomic(ctx context.Context, fn func(context.Context) error) error {
	return r.withSchema(ctx, func(txctx context.Context) error { return r.Store.Atomic(txctx, fn) })
}

func (r *paidNotificationConcurrentRepo) Order(ctx context.Context, id string, lock bool) (shop.Order, error) {
	var order shop.Order
	err := r.withSchema(ctx, func(txctx context.Context) error {
		var err error
		order, err = r.Store.Order(txctx, id, lock)
		return err
	})
	return order, err
}

type paidNotificationBarrierProvider struct {
	arrived chan struct{}
	release chan struct{}
	calls   atomic.Int32
}

func (*paidNotificationBarrierProvider) ID() string      { return "concurrent-test" }
func (*paidNotificationBarrierProvider) Available() bool { return true }
func (*paidNotificationBarrierProvider) Request(context.Context, shop.Gateway, commerce.PaymentRequest) (commerce.PaymentResult, error) {
	return commerce.PaymentResult{}, errors.New("payment request is outside this verification test")
}
func (p *paidNotificationBarrierProvider) Verify(ctx context.Context, _ shop.Gateway, order shop.Order) (string, error) {
	if order.PaymentStatus != "pending" || order.Authority == "" {
		return "", errors.New("verification provider did not receive a pending bound payment")
	}
	p.calls.Add(1)
	select {
	case p.arrived <- struct{}{}:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	select {
	case <-p.release:
		return "VERIFIED-" + order.ID, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

type paidNotificationBarrierRegistry struct {
	provider *paidNotificationBarrierProvider
}

func (r paidNotificationBarrierRegistry) Provider(id string) (commerce.PaymentProvider, bool) {
	return r.provider, id == r.provider.ID()
}

func TestConcurrentGatewayVerificationQueuesExactlyOnePaidNotification(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	db, err := kitpg.Connect(ctx, kitpg.Config{URL: os.Getenv("DATABASE_URL"), MaxConns: 4, PreparedStatements: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	schema := "storefront_paid_race_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if _, err := db.Querier(cleanup).Exec(cleanup, "DROP SCHEMA IF EXISTS "+pgx.Identifier{schema}.Sanitize()+" CASCADE"); err != nil {
			t.Errorf("remove isolated verification schema: %v", err)
		}
	})
	repo := &paidNotificationConcurrentRepo{Store: &store.Store{DB: db, Secret: []byte(strings.Repeat("r", 32))}, schema: schema}
	user := shop.User{ID: uuid.NewString(), Phone: "+989120009954", Role: "customer"}
	order := shop.Order{
		ID: uuid.NewString(), UserID: user.ID, Key: uuid.NewString(), Gateway: "concurrent-test", Authority: "authority-" + uuid.NewString(),
		Status: "awaiting_payment", PaymentStatus: "pending", Quote: shop.Quote{Total: 1000000},
		CreatedAt: time.Now().UTC(), ExpiresAt: time.Now().UTC().Add(time.Hour),
	}
	err = db.WithTx(ctx, func(txctx context.Context) error {
		if _, err := db.Querier(txctx).Exec(txctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize()); err != nil {
			return err
		}
		if _, err := db.Querier(txctx).Exec(txctx, "SET LOCAL search_path TO "+pgx.Identifier{schema}.Sanitize()); err != nil {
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
			if _, err := db.Querier(txctx).Exec(txctx, strings.Split(string(body), "-- +goose Down")[0], pgx.QueryExecModeSimpleProtocol); err != nil {
				return fmt.Errorf("%s: %w", file, err)
			}
		}
		settings := shop.Settings{Revision: 1, Name: "Verification concurrency test", Modules: map[string]bool{}, OrderNotifications: shop.OrderNotificationSettings{Enabled: true, Provider: "telegram", GroupID: "-1001234567890", BotToken: "123456:concurrent_test_notification_secret"}}
		if err := repo.SaveSettings(txctx, settings); err != nil {
			return err
		}
		if err := repo.SaveUser(txctx, user); err != nil {
			return err
		}
		return repo.SaveOrder(txctx, order)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.withSchema(ctx, func(txctx context.Context) error {
		var events int
		if err := db.Querier(txctx).QueryRow(txctx, "SELECT count(*) FROM shop_order_notifications").Scan(&events); err != nil {
			return err
		}
		if events != 0 {
			return errors.New("unpaid registration queued an order notification")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	provider := &paidNotificationBarrierProvider{arrived: make(chan struct{}, 2), release: make(chan struct{})}
	service := commerce.New(repo, paidNotificationBarrierRegistry{provider}, "http://verification.localhost")
	type verificationResult struct {
		order shop.Order
		err   error
	}
	results := make(chan verificationResult, 2)
	var group sync.WaitGroup
	t.Cleanup(func() { cancel(); group.Wait() })
	for range 2 {
		group.Add(1)
		go func() {
			defer group.Done()
			out, err := service.Verify(ctx, order.ID)
			results <- verificationResult{order: out, err: err}
		}()
	}
	for range 2 {
		select {
		case <-provider.arrived:
		case result := <-results:
			t.Fatalf("verification returned before both independent provider calls reached the barrier: %v", result.err)
		case <-ctx.Done():
			t.Fatalf("concurrent provider calls did not reach barrier: %v", ctx.Err())
		}
	}
	close(provider.release)
	for range 2 {
		select {
		case result := <-results:
			if result.err != nil || result.order.PaymentStatus != "paid" || result.order.Reference != "VERIFIED-"+order.ID {
				t.Fatalf("concurrent verification failed: status=%q reference=%q error=%v", result.order.PaymentStatus, result.order.Reference, result.err)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	if provider.calls.Load() != 2 {
		t.Fatal("test did not exercise two concurrent gateway verifications")
	}
	// A repeated callback after commit must return the saved paid order without
	// another external verification or a second durable notification event.
	if out, err := service.Verify(ctx, order.ID); err != nil || out.PaymentStatus != "paid" || provider.calls.Load() != 2 {
		t.Fatalf("sequential duplicate callback reverified or failed: %v", err)
	}
	if err := repo.withSchema(ctx, func(txctx context.Context) error {
		var audits, totalEvents, verifiedEvents int
		if err := db.Querier(txctx).QueryRow(txctx, `SELECT count(*) FROM shop_audit WHERE subject=$1 AND actor='gateway' AND action='payment.verified'`, order.ID).Scan(&audits); err != nil {
			return err
		}
		if err := db.Querier(txctx).QueryRow(txctx, `SELECT count(*),count(*) FILTER(WHERE verified AND state='pending') FROM shop_order_notifications WHERE id=$1`, order.ID).Scan(&totalEvents, &verifiedEvents); err != nil {
			return err
		}
		if audits != 1 || totalEvents != 1 || verifiedEvents != 1 {
			return fmt.Errorf("concurrent callback duplicated payment evidence or outbox: audits=%d events=%d verified=%d", audits, totalEvents, verifiedEvents)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
