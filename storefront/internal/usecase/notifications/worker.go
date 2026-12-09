// Package notifications delivers committed order events independently of checkout.
package notifications

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

type Events interface {
	ClaimOrderNotification(context.Context) (shop.OrderNotificationEvent, error)
	CompleteOrderNotification(context.Context, shop.OrderNotificationEvent) error
	RetryOrderNotification(context.Context, shop.OrderNotificationEvent, time.Duration, string) error
}

type Sender interface {
	Send(context.Context, shop.OrderNotificationSettings, shop.Order) error
}

type Worker struct {
	events   Events
	sender   Sender
	log      *slog.Logger
	wake     chan struct{}
	recovery time.Duration
	after    func(time.Duration) <-chan time.Time
}

func NewWorker(events Events, sender Sender, log *slog.Logger) *Worker {
	if log == nil {
		log = slog.Default()
	}
	return &Worker{events: events, sender: sender, log: log, wake: make(chan struct{}, 1), recovery: time.Minute, after: time.After}
}

func (w *Worker) Notify() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

func (w *Worker) Run(ctx context.Context) {
	w.process(ctx) // Recovery of committed work from the previous process.
	recovery := w.after(w.recovery)
	for {
		select {
		case <-ctx.Done():
			return
		case <-w.wake:
			w.process(ctx)
		case <-recovery:
			w.process(ctx)
			recovery = w.after(w.recovery)
		}
	}
}

func (w *Worker) process(ctx context.Context) {
	// Never scan orders. Indexed outbox claims are bounded even during a burst,
	// and each remote request gets its own cancellable deadline.
	for range 16 {
		claimCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		event, err := w.events.ClaimOrderNotification(claimCtx)
		cancel()
		if errors.Is(err, shop.ErrNotFound) || ctx.Err() != nil {
			return
		}
		if err != nil {
			w.log.Warn("order notification claim deferred")
			return
		}
		if !event.Config.Enabled || !shop.PaidOrderNotificationEligible(event.Order) {
			// An old, refunded or unconfirmed order is suppressed, never counted
			// as a successfully delivered notification.
			event.Config.Enabled = false
			w.complete(ctx, event)
			continue
		}
		sendCtx, stop := context.WithTimeout(ctx, 25*time.Second)
		err = w.sender.Send(sendCtx, event.Config, event.Order)
		stop()
		if err == nil {
			w.complete(ctx, event)
			continue
		}
		if ctx.Err() != nil {
			return // Lease recovery after restart; never acknowledge an unknown send.
		}
		code, delay := failure(err, event.Attempts)
		retryCtx, done := context.WithTimeout(ctx, 5*time.Second)
		retryErr := w.events.RetryOrderNotification(retryCtx, event, delay, code)
		done()
		if retryErr != nil {
			w.log.Warn("order notification retry acknowledgement deferred")
		} else {
			w.log.Warn("order notification delivery deferred", "provider", event.Config.Provider, "code", code)
		}
	}
	w.Notify()
}

func (w *Worker) complete(ctx context.Context, event shop.OrderNotificationEvent) {
	work, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := w.events.CompleteOrderNotification(work, event); err != nil && ctx.Err() == nil {
		w.log.Warn("order notification acknowledgement deferred")
	}
}

func failure(err error, attempts int) (string, time.Duration) {
	code := "unknown"
	var coded interface{ Code() string }
	if errors.As(err, &coded) {
		code = shop.NotificationErrorCode(coded.Code())
	}
	var permanent interface{ Permanent() bool }
	if errors.As(err, &permanent) && permanent.Permanent() {
		return code, -1
	}
	delay := time.Minute * time.Duration(1<<min(max(attempts-1, 0), 6))
	delay = min(delay, time.Hour)
	var limited interface{ RetryAfter() time.Duration }
	if errors.As(err, &limited) {
		delay = max(delay, min(limited.RetryAfter(), 24*time.Hour))
	}
	return code, delay
}
