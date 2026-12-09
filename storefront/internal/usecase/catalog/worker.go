package catalog

import (
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"time"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

type Events interface {
	ClaimCatalogEvent(context.Context) (shop.CatalogEvent, error)
	CompleteCatalogEvent(context.Context, shop.CatalogEvent) error
	RetryCatalogEvent(context.Context, shop.CatalogEvent, time.Duration) error
}

type Invalidator interface {
	Invalidate(context.Context, int64) error
}

// Worker is push driven. The timer is a crash-recovery sweep, not a catalog
// scanner: it checks one coalesced durable outbox row, at most once per minute
// while idle. PostgreSQL transaction pooling cannot support LISTEN/NOTIFY.
type Worker struct {
	events        Events
	target        Invalidator
	log           *slog.Logger
	wake          chan struct{}
	recovery      time.Duration
	maintainedDay string
	ready         <-chan struct{}

	// Testing can replace the clock without introducing short production polls.
	after func(time.Duration) <-chan time.Time
}

func NewWorker(events Events, target Invalidator, log *slog.Logger) *Worker {
	if log == nil {
		log = slog.Default()
	}
	return &Worker{events: events, target: target, log: log, wake: make(chan struct{}, 1), recovery: time.Minute, after: time.After}
}

// WaitForCache delays outbox claims until the first successful connection,
// while daily PostgreSQL popularity maintenance still runs independently.
// Set this before Run. A nil channel means the target is already ready.
func (w *Worker) WaitForCache(ready <-chan struct{}) { w.ready = ready }

// Notify is safe inside an after-commit hook: it never queries or waits for
// Redis, and bursts coalesce into one pending wake.
func (w *Worker) Notify() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

func (w *Worker) Run(ctx context.Context) {
	w.maintain(ctx)
	ready := w.ready
	if ready == nil {
		w.process(ctx) // Recover committed events left by a previous process.
	}
	recovery := w.after(w.nextRecovery())
	for {
		select {
		case <-ctx.Done():
			return
		case <-ready:
			ready = nil
			w.process(ctx)
		case <-w.wake:
			// A transaction may update many variants and several requests may
			// commit together. Coalesce that short burst before claiming once.
			debounce := time.NewTimer(20 * time.Millisecond)
			select {
			case <-ctx.Done():
				debounce.Stop()
				return
			case <-debounce.C:
			}
			select {
			case <-w.wake:
			default:
			}
			if ready == nil {
				w.process(ctx)
			}
		case <-recovery:
			w.maintain(ctx)
			if ready == nil {
				w.process(ctx)
			}
			recovery = w.after(w.nextRecovery())
		}
	}
}

func (w *Worker) maintain(ctx context.Context) {
	maintenance, ok := w.events.(interface{ RefreshCatalogPopularity(context.Context) error })
	day := time.Now().UTC().Format("2006-01-02")
	if !ok || w.maintainedDay == day {
		return
	}
	work, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := maintenance.RefreshCatalogPopularity(work); err != nil {
		w.log.Warn("catalog popularity aging deferred")
		return
	}
	w.maintainedDay = day
}

func (w *Worker) nextRecovery() time.Duration {
	return w.recovery + time.Duration(rand.Float64()*0.1*float64(w.recovery))
}

func (w *Worker) process(ctx context.Context) {
	work, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	// One coalesced event normally suffices. Bound draining under sustained
	// writes so cancellation, wake coalescing and request traffic stay fair.
	for range 8 {
		event, err := w.events.ClaimCatalogEvent(work)
		if errors.Is(err, shop.ErrNotFound) {
			return
		}
		if err != nil {
			if ctx.Err() == nil {
				w.log.Warn("catalog outbox recovery deferred")
			}
			return
		}
		if err := w.target.Invalidate(work, event.Revision); err != nil {
			// The row remains durable until Redis acknowledges the atomic max.
			// Retry no sooner than the infrequent recovery sweep on outages.
			_ = w.events.RetryCatalogEvent(work, event, w.recovery)
			w.log.Warn("catalog cache invalidation deferred; database fallback remains available")
			return
		}
		if err := w.events.CompleteCatalogEvent(work, event); err != nil {
			w.log.Warn("catalog outbox acknowledgement deferred")
			return
		}
	}
	w.Notify()
}
