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

func TestOrderNotificationOutboxAtomicIdempotentEncryptedAndRecoverable(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	db, err := kitpg.Connect(ctx, kitpg.Config{URL: os.Getenv("DATABASE_URL"), MaxConns: 2, PreparedStatements: true})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rollback := errors.New("rollback notification fixtures")
	err = db.WithTx(ctx, func(ctx context.Context) error {
		schema := "storefront_notifications_" + strings.ReplaceAll(uuid.NewString(), "-", "")
		if _, err := db.Querier(ctx).Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize()); err != nil {
			return err
		}
		if _, err := db.Querier(ctx).Exec(ctx, "SET LOCAL search_path TO "+pgx.Identifier{schema}.Sanitize()); err != nil {
			return err
		}
		repo := &store.Store{DB: db, Secret: []byte(strings.Repeat("n", 32))}
		config := shop.OrderNotificationSettings{Enabled: true, Provider: "telegram", GroupID: "-1001234567890", BotToken: "123456:private_notification_secret_abcdefgh"}
		settings := shop.Settings{Revision: 1, Name: "Notification test", Modules: map[string]bool{}, OrderNotifications: config}
		user := shop.User{ID: uuid.NewString(), Phone: "+989120009951", Role: "customer"}
		makeOrder := func() shop.Order {
			return shop.Order{ID: uuid.NewString(), UserID: user.ID, Key: uuid.NewString(), Gateway: "demo", Authority: uuid.NewString(), Status: "awaiting_payment", PaymentStatus: "pending", Quote: shop.Quote{Total: 1000000, Lines: []shop.OrderLine{}}, CreatedAt: time.Now().UTC(), ExpiresAt: time.Now().UTC().Add(time.Hour)}
		}

		savePaid := func(ctx context.Context, order shop.Order) error {
			order.PaymentStatus, order.Status, order.Reference = "paid", "processing", "verified-"+order.ID
			if err := repo.SaveOrder(ctx, order); err != nil {
				return err
			}
			if err := repo.Audit(ctx, "gateway", "payment.verified", order.ID); err != nil {
				return err
			}
			return repo.EnqueuePaidOrderNotification(ctx, order)
		}
		files, err := fs.Glob(migrations.FS, "*.sql")
		if err != nil {
			return err
		}
		var legacyOrders [3]shop.Order
		for _, file := range files {
			if file == "20261123000007_order_notifications.sql" {
				// Even with settings enabled, a migration must never send a store's
				// historical orders to a newly configured group.
				if err := repo.SaveSettings(ctx, settings); err != nil {
					return err
				}
				if err := repo.SaveUser(ctx, user); err != nil {
					return err
				}
				if err := repo.SaveOrder(ctx, makeOrder()); err != nil {
					return err
				}
			}
			if file == "20261123000008_paid_order_notifications.sql" {
				for i := range legacyOrders {
					legacyOrders[i] = makeOrder()
					if err := repo.SaveOrder(ctx, legacyOrders[i]); err != nil {
						return err
					}
				}
				if _, err := db.Querier(ctx).Exec(ctx, "UPDATE shop_order_notifications SET state='failed' WHERE id=$1", legacyOrders[1].ID); err != nil {
					return err
				}
				if _, err := db.Querier(ctx).Exec(ctx, "UPDATE shop_order_notifications SET state='sent',sent_at=clock_timestamp() WHERE id=$1", legacyOrders[2].ID); err != nil {
					return err
				}
			}
			body, err := migrations.FS.ReadFile(file)
			if err != nil {
				return err
			}
			if _, err = db.Querier(ctx).Exec(ctx, strings.Split(string(body), "-- +goose Down")[0], pgx.QueryExecModeSimpleProtocol); err != nil {
				return fmt.Errorf("%s: %w", file, err)
			}
		}
		var suppressed, sent int
		if err := db.Querier(ctx).QueryRow(ctx, "SELECT count(*) FILTER(WHERE state='suppressed'),count(*) FILTER(WHERE state='sent') FROM shop_order_notifications WHERE NOT verified").Scan(&suppressed, &sent); err != nil || suppressed != 2 || sent != 1 {
			return errors.New("migration did not suppress legacy created jobs and retain sent tombstones")
		}
		for _, legacy := range legacyOrders {
			if err := savePaid(ctx, legacy); err != nil {
				return err
			}
			if err := savePaid(ctx, legacy); err != nil {
				return err
			}
		}
		var revived int
		if err := db.Querier(ctx).QueryRow(ctx, "SELECT count(*) FILTER(WHERE verified AND state='pending'),count(*) FILTER(WHERE NOT verified AND state='sent') FROM shop_order_notifications").Scan(&revived, &sent); err != nil || revived != 2 || sent != 1 {
			return errors.New("first verified payment failed to revive legacy unsent jobs exactly once")
		}
		if _, err := db.Querier(ctx).Exec(ctx, "DELETE FROM shop_order_notifications WHERE id=ANY($1::text[])", []string{legacyOrders[0].ID, legacyOrders[1].ID, legacyOrders[2].ID}); err != nil {
			return err
		}
		count := func() (int, error) {
			var n int
			err := db.Querier(ctx).QueryRow(ctx, "SELECT count(*) FROM shop_order_notifications WHERE verified").Scan(&n)
			return n, err
		}
		if n, err := count(); err != nil || n != 0 {
			return errors.New("notification migration backfilled historical orders")
		}
		wakes := 0
		repo.AfterOrderNotificationCommit = func() { wakes++ }
		// The enclosing fixture transaction uses a savepoint to observe rollback
		// while keeping its isolated schema alive for subsequent assertions.
		if _, err := db.Querier(ctx).Exec(ctx, "SAVEPOINT notification_rollback"); err != nil {
			return err
		}
		transactionFailure := errors.New("rollback order")
		if err := repo.Atomic(ctx, func(ctx context.Context) error {
			for _, paymentStatus := range []string{"pending", "refunded", "canceled", "failed"} {
				ineligible := makeOrder()
				if err := savePaid(ctx, ineligible); err != nil {
					return err
				}
				ineligible.PaymentStatus = paymentStatus
				if err := repo.SaveOrder(ctx, ineligible); err != nil {
					return err
				}
				event, err := repo.ClaimOrderNotification(ctx)
				if err != nil || event.Config.Enabled {
					return errors.New("delivery exposed configuration for an order no longer paid")
				}
				if err := repo.CompleteOrderNotification(ctx, event); err != nil {
					return err
				}
			}
			unaudited := makeOrder()
			unaudited.PaymentStatus, unaudited.Reference = "paid", "forged-without-verification"
			if err := repo.SaveOrder(ctx, unaudited); err != nil {
				return err
			}
			if err := repo.EnqueuePaidOrderNotification(ctx, unaudited); err != nil {
				return err
			}
			if _, err := repo.ClaimOrderNotification(ctx); !errors.Is(err, shop.ErrNotFound) {
				return errors.New("unaudited paid row produced a notification")
			}
			if err := savePaid(ctx, makeOrder()); err != nil {
				return err
			}
			return transactionFailure
		}); !errors.Is(err, transactionFailure) {
			return err
		}
		if _, err := db.Querier(ctx).Exec(ctx, "ROLLBACK TO SAVEPOINT notification_rollback"); err != nil {
			return err
		}
		if n, err := count(); err != nil || n != 0 || wakes != 0 {
			return errors.New("rolled back order queued or woke notification delivery")
		}
		order := makeOrder()
		if err := repo.Atomic(ctx, func(ctx context.Context) error {
			if err := repo.SaveOrder(ctx, order); err != nil {
				return err
			}
			return repo.SaveOrder(ctx, order)
		}); err != nil {
			return err
		}
		if n, err := count(); err != nil || n != 0 || wakes != 0 {
			return errors.New("unpaid order registration queued an alert")
		}
		if err := repo.Atomic(ctx, func(ctx context.Context) error {
			if err := savePaid(ctx, order); err != nil {
				return err
			}
			return savePaid(ctx, order)
		}); err != nil {
			return err
		}
		if n, err := count(); err != nil || n != 1 || wakes != 1 {
			return errors.New("order upsert duplicated outbox or transaction wake")
		}
		if err := repo.Atomic(ctx, func(ctx context.Context) error { return repo.Audit(ctx, user.ID, "test", "test") }); err != nil {
			return err
		}
		if wakes != 1 {
			return errors.New("unrelated transaction woke notification worker")
		}
		var storage string
		if err := db.Querier(ctx).QueryRow(ctx, `SELECT configuration::text FROM shop_order_notifications WHERE id=$1`, order.ID).Scan(&storage); err != nil {
			return err
		}
		if strings.Contains(storage, config.BotToken) {
			return errors.New("outbox stored plaintext bot token")
		}
		first, err := repo.ClaimOrderNotification(ctx)
		if err != nil || first.Order.ID != order.ID || first.Config.BotToken != config.BotToken || first.Attempts != 1 || first.Lease == "" {
			return errors.New("committed event did not reconstruct private delivery configuration")
		}
		if _, err := repo.ClaimOrderNotification(ctx); !errors.Is(err, shop.ErrNotFound) {
			return errors.New("leased event claimed twice")
		}
		if _, err := db.Querier(ctx).Exec(ctx, "UPDATE shop_order_notifications SET leased_until=clock_timestamp()-interval '1 second' WHERE id=$1", order.ID); err != nil {
			return err
		}
		second, err := repo.ClaimOrderNotification(ctx)
		if err != nil || second.Lease == first.Lease || second.Attempts != 2 {
			return errors.New("expired notification lease was not recovered")
		}
		if err := repo.CompleteOrderNotification(ctx, first); err != nil {
			return err
		}
		if err := repo.RetryOrderNotification(ctx, second, 0, "network"); err != nil {
			return err
		}
		third, err := repo.ClaimOrderNotification(ctx)
		if err != nil || third.Attempts != 3 {
			return errors.New("stale acknowledgement removed another worker's lease")
		}
		if err := repo.RetryOrderNotification(ctx, third, -1, "unauthorized"); err != nil {
			return err
		}
		status, err := repo.OrderNotificationStatus(ctx)
		if err != nil || status.Failed != 1 || status.Pending != 0 || status.LastErrorCode != "unauthorized" {
			return errors.New("permanent delivery failure not exposed safely")
		}
		settings.Name = "Unrelated branding change"
		if err := repo.SaveSettings(ctx, settings); err != nil {
			return err
		}
		status, err = repo.OrderNotificationStatus(ctx)
		if err != nil || status.Failed != 1 {
			return errors.New("unrelated branding write requeued a permanent notification failure")
		}
		settings.OrderNotifications.BotToken = "123456:corrected_notification_secret_abcdefgh"
		if err := repo.SaveSettings(ctx, settings); err != nil {
			return err
		}
		fourth, err := repo.ClaimOrderNotification(ctx)
		if err != nil || fourth.Config.BotToken != settings.OrderNotifications.BotToken {
			return errors.New("credential correction did not retry using the fresh token")
		}
		if err := repo.CompleteOrderNotification(ctx, fourth); err != nil {
			return err
		}
		status, err = repo.OrderNotificationStatus(ctx)
		if err != nil || status.Sent != 1 || status.Failed != 0 || status.LastSentAt == nil || status.LastErrorCode != "" {
			return errors.New("successful acknowledgement/status failed")
		}
		if err := db.Querier(ctx).QueryRow(ctx, `SELECT configuration::text FROM shop_order_notifications WHERE id=$1`, order.ID).Scan(&storage); err != nil || storage != "{}" {
			return errors.New("completed outbox retained private configuration")
		}
		if err := savePaid(ctx, makeOrder()); err != nil {
			return err
		}
		settings.OrderNotifications.GroupID = "-1009999999999"
		if err := repo.SaveSettings(ctx, settings); err != nil {
			return err
		}
		moved, err := repo.ClaimOrderNotification(ctx)
		if err != nil || moved.Config.Enabled || moved.Config.BotToken != "" {
			return errors.New("old queued event was rerouted to a new group")
		}
		if err := repo.CompleteOrderNotification(ctx, moved); err != nil {
			return err
		}
		settings.OrderNotifications = shop.OrderNotificationSettings{}
		if err := repo.SaveSettings(ctx, settings); err != nil {
			return err
		}
		got, err := repo.Settings(ctx, false)
		if err != nil || got.OrderNotifications.Enabled || got.OrderNotifications.BotToken != "" {
			return errors.New("zero notification config resurrected old secret during settings merge")
		}
		if err := repo.SaveOrder(ctx, makeOrder()); err != nil {
			return err
		}
		if _, err := repo.ClaimOrderNotification(ctx); !errors.Is(err, shop.ErrNotFound) {
			return errors.New("disabled integration queued new orders")
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("notification integration: %v", err)
	}
}
