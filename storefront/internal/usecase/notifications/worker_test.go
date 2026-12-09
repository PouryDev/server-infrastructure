package notifications

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

type retryCall struct {
	event shop.OrderNotificationEvent
	delay time.Duration
	code  string
}
type eventFixture struct {
	events    []shop.OrderNotificationEvent
	completed []shop.OrderNotificationEvent
	retries   []retryCall
	claims    int
}

func (f *eventFixture) ClaimOrderNotification(context.Context) (shop.OrderNotificationEvent, error) {
	f.claims++
	if len(f.events) == 0 {
		return shop.OrderNotificationEvent{}, shop.ErrNotFound
	}
	e := f.events[0]
	f.events = f.events[1:]
	return e, nil
}
func (f *eventFixture) CompleteOrderNotification(_ context.Context, e shop.OrderNotificationEvent) error {
	f.completed = append(f.completed, e)
	return nil
}
func (f *eventFixture) RetryOrderNotification(_ context.Context, e shop.OrderNotificationEvent, d time.Duration, code string) error {
	f.retries = append(f.retries, retryCall{e, d, code})
	return nil
}

type senderFunc func(context.Context, shop.OrderNotificationSettings, shop.Order) error

func (fn senderFunc) Send(c context.Context, s shop.OrderNotificationSettings, o shop.Order) error {
	return fn(c, s, o)
}

type deliveryError struct {
	code      string
	wait      time.Duration
	permanent bool
}

func (e deliveryError) Error() string             { return "private token must never appear in diagnostics" }
func (e deliveryError) Code() string              { return e.code }
func (e deliveryError) RetryAfter() time.Duration { return e.wait }
func (e deliveryError) Permanent() bool           { return e.permanent }

func confirmedOrder(id string) shop.Order {
	return shop.Order{ID: id, PaymentStatus: "paid", Gateway: "zibal", Authority: "authority", Reference: "confirmed", Quote: shop.Quote{Total: 100000}}
}

func TestDeliveryRetryClassification(t *testing.T) {
	for _, tc := range []struct {
		err      error
		attempts int
		code     string
		delay    time.Duration
	}{
		{errors.New("raw credential"), 1, "unknown", time.Minute},
		{deliveryError{code: "network"}, 4, "network", 8 * time.Minute},
		{deliveryError{code: "network"}, 90, "network", time.Hour},
		{deliveryError{code: "rate_limited", wait: 12 * time.Minute}, 1, "rate_limited", 12 * time.Minute},
		{deliveryError{code: "rate_limited", wait: 72 * time.Hour}, 1, "rate_limited", 24 * time.Hour},
		{deliveryError{code: "unauthorized", permanent: true}, 1, "unauthorized", -1},
		{deliveryError{code: "https://token.invalid/private"}, 1, "unknown", time.Minute},
	} {
		code, delay := failure(tc.err, tc.attempts)
		if code != tc.code || delay != tc.delay {
			t.Errorf("classification: got %s %v expected %s %v", code, delay, tc.code, tc.delay)
		}
	}
}

func TestWorkerSuppressesDisabledEventsRetriesFailuresAndAcknowledgesSuccess(t *testing.T) {
	config := shop.OrderNotificationSettings{Enabled: true, Provider: "telegram", BotToken: "private-bot-token", GroupID: "-1001234"}
	f := &eventFixture{events: []shop.OrderNotificationEvent{
		{ID: "disabled", Order: shop.Order{ID: "disabled"}},
		{ID: "success", Order: confirmedOrder("success"), Config: config, Attempts: 1},
		{ID: "temporary", Order: confirmedOrder("temporary"), Config: config, Attempts: 2},
		{ID: "permanent", Order: confirmedOrder("permanent"), Config: config, Attempts: 1},
	}}
	var log bytes.Buffer
	var calls []string
	w := NewWorker(f, senderFunc(func(ctx context.Context, _ shop.OrderNotificationSettings, o shop.Order) error {
		if _, ok := ctx.Deadline(); !ok {
			t.Error("send has no deadline")
		}
		calls = append(calls, o.ID)
		switch o.ID {
		case "temporary":
			return deliveryError{code: "network"}
		case "permanent":
			return deliveryError{code: "forbidden", permanent: true}
		default:
			return nil
		}
	}), slog.New(slog.NewTextHandler(&log, nil)))
	w.process(context.Background())
	if strings.Join(calls, ",") != "success,temporary,permanent" || len(f.completed) != 2 || len(f.retries) != 2 || f.retries[0].delay != 2*time.Minute || f.retries[1].delay != -1 {
		t.Fatalf("wrong dispatch state: calls=%v completed=%d retries=%d", calls, len(f.completed), len(f.retries))
	}
	if strings.Contains(log.String(), "private") || strings.Contains(log.String(), config.BotToken) || strings.Contains(log.String(), config.GroupID) {
		t.Fatal("private provider error or configuration leaked in logs")
	}
}

func TestWorkerSuppressesUnpaidRefundedFreeAndUnconfirmedOrders(t *testing.T) {
	config := shop.OrderNotificationSettings{Enabled: true, Provider: "telegram", BotToken: "private-bot-token", GroupID: "-1001234"}
	f := &eventFixture{}
	for _, paymentStatus := range []string{"pending", "unpaid", "failed", "refunded", "canceled"} {
		order := confirmedOrder(paymentStatus)
		order.PaymentStatus = paymentStatus
		f.events = append(f.events, shop.OrderNotificationEvent{ID: order.ID, Order: order, Config: config})
	}
	for _, mutate := range []func(*shop.Order){
		func(o *shop.Order) { o.Gateway = "free" },
		func(o *shop.Order) { o.Gateway = "" },
		func(o *shop.Order) { o.Authority = "" },
		func(o *shop.Order) { o.Reference = " " },
		func(o *shop.Order) { o.Quote.Total = 0 },
	} {
		order := confirmedOrder("unconfirmed")
		mutate(&order)
		f.events = append(f.events, shop.OrderNotificationEvent{ID: order.ID, Order: order, Config: config})
	}
	count := len(f.events)
	w := NewWorker(f, senderFunc(func(context.Context, shop.OrderNotificationSettings, shop.Order) error {
		t.Fatal("an ineligible payment reached the messaging provider")
		return nil
	}), nil)
	w.process(context.Background())
	if len(f.completed) != count || len(f.retries) != 0 {
		t.Fatal("ineligible payments must be suppressed without delivery retries")
	}
	for _, event := range f.completed {
		if event.Config.Enabled {
			t.Fatal("suppressed payment was incorrectly acknowledged as sent")
		}
	}
}

func TestVerifiedPaymentStillNotifiesWhenFulfillmentNeedsReview(t *testing.T) {
	for _, status := range []string{"payment_review", "cancel_pending"} {
		t.Run(status, func(t *testing.T) {
			order := confirmedOrder(status)
			order.Status = status
			f := &eventFixture{events: []shop.OrderNotificationEvent{{ID: order.ID, Order: order, Config: shop.OrderNotificationSettings{Enabled: true}}}}
			calls := 0
			NewWorker(f, senderFunc(func(context.Context, shop.OrderNotificationSettings, shop.Order) error { calls++; return nil }), nil).process(context.Background())
			if calls != 1 || len(f.completed) != 1 || !f.completed[0].Config.Enabled {
				t.Fatal("a verified payment was hidden because fulfillment requires review")
			}
		})
	}
}

func TestWorkerRecoversAtStartupThenSleepsUntilWakeAndStops(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var mu sync.Mutex
	claims := 0
	claimed := make(chan struct{}, 10)
	events := &sleeperEvents{claim: func() {
		mu.Lock()
		claims++
		mu.Unlock()
		claimed <- struct{}{}
	}}
	w := NewWorker(events, senderFunc(func(context.Context, shop.OrderNotificationSettings, shop.Order) error { return nil }), nil)
	timer := make(chan time.Time)
	w.after = func(delay time.Duration) <-chan time.Time {
		if delay != time.Minute {
			t.Errorf("recovery must be sparse: %v", delay)
		}
		return timer
	}
	done := make(chan struct{})
	go func() { defer close(done); w.Run(ctx) }()
	select {
	case <-claimed:
	case <-time.After(time.Second):
		t.Fatal("committed startup recovery did not run")
	}
	w.Notify()
	select {
	case <-claimed:
	case <-time.After(time.Second):
		t.Fatal("push notification did not wake worker")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("shutdown did not stop worker")
	}
	mu.Lock()
	defer mu.Unlock()
	if claims != 2 {
		t.Fatalf("worker polled without an event: %d", claims)
	}
}

type sleeperEvents struct{ claim func() }

func (f *sleeperEvents) ClaimOrderNotification(context.Context) (shop.OrderNotificationEvent, error) {
	f.claim()
	return shop.OrderNotificationEvent{}, shop.ErrNotFound
}
func (*sleeperEvents) CompleteOrderNotification(context.Context, shop.OrderNotificationEvent) error {
	return nil
}
func (*sleeperEvents) RetryOrderNotification(context.Context, shop.OrderNotificationEvent, time.Duration, string) error {
	return nil
}
