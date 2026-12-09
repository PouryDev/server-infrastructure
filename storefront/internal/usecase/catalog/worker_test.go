package catalog

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

type eventStub struct {
	mu                         sync.Mutex
	event                      shop.CatalogEvent
	claims, completed, retried int
	next                       time.Time
}

func (e *eventStub) ClaimCatalogEvent(context.Context) (shop.CatalogEvent, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.claims++
	if e.event.Revision == 0 || time.Now().Before(e.next) {
		return shop.CatalogEvent{}, shop.ErrNotFound
	}
	return e.event, nil
}
func (e *eventStub) CompleteCatalogEvent(_ context.Context, event shop.CatalogEvent) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.completed++
	if e.event.Revision == event.Revision {
		e.event = shop.CatalogEvent{}
	}
	return nil
}
func (e *eventStub) RetryCatalogEvent(_ context.Context, _ shop.CatalogEvent, delay time.Duration) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.retried++
	e.next = time.Now().Add(delay)
	return nil
}

type invalidatorStub struct {
	mu        sync.Mutex
	revisions []int64
	err       error
}

type maintainedEvents struct {
	*eventStub
	maintenance int
}

func (e *maintainedEvents) RefreshCatalogPopularity(context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.maintenance++
	return nil
}

func TestMaintenanceRunsBeforeCacheReadyAndShutdownDoesNotWait(t *testing.T) {
	events := &maintainedEvents{eventStub: &eventStub{}}
	worker := NewWorker(events, &invalidatorStub{}, quietLog())
	ready := make(chan struct{})
	worker.WaitForCache(ready)
	stop := startTestWorker(t, worker)
	eventually(t, func() bool { events.mu.Lock(); defer events.mu.Unlock(); return events.maintenance == 1 })
	events.mu.Lock()
	if events.claims != 0 {
		t.Fatal("claimed outbox before Redis was ready")
	}
	events.mu.Unlock()
	close(ready)
	eventually(t, func() bool { events.mu.Lock(); defer events.mu.Unlock(); return events.claims == 1 })
	stop()
	worker = NewWorker(events, &invalidatorStub{}, quietLog())
	worker.WaitForCache(make(chan struct{}))
	stop = startTestWorker(t, worker)
	stop() // Must cancel a readiness wait even if Redis never becomes ready.
}

func (i *invalidatorStub) Invalidate(_ context.Context, revision int64) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.revisions = append(i.revisions, revision)
	return i.err
}
func eventually(t *testing.T, condition func() bool) {
	t.Helper()
	end := time.Now().Add(time.Second)
	for time.Now().Before(end) {
		if condition() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("condition not met")
}
func startTestWorker(t *testing.T, worker *Worker) func() {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	worker.after = func(time.Duration) <-chan time.Time { return make(chan time.Time) }
	go func() { defer close(done); worker.Run(ctx) }()
	return func() { cancel(); <-done }
}
func TestWorkerIdleDoesNotPollAndCommitBurstsCoalesce(t *testing.T) {
	events, target := &eventStub{}, &invalidatorStub{}
	worker := NewWorker(events, target, quietLog())
	defer startTestWorker(t, worker)()
	eventually(t, func() bool { events.mu.Lock(); defer events.mu.Unlock(); return events.claims == 1 })
	time.Sleep(25 * time.Millisecond)
	events.mu.Lock()
	if events.claims != 1 {
		t.Fatal("idle worker polled database")
	}
	events.event = shop.CatalogEvent{Revision: 42, Lease: "lease"}
	events.mu.Unlock()
	for range 100 {
		worker.Notify()
	}
	eventually(t, func() bool { events.mu.Lock(); defer events.mu.Unlock(); return events.completed == 1 })
	events.mu.Lock()
	defer events.mu.Unlock()
	if events.claims > 4 {
		t.Fatalf("commit burst caused %d outbox reads", events.claims)
	}
}
func TestStartupRecoversEventWithoutWakeAndFailedInvalidationRemainsDurable(t *testing.T) {
	events := &eventStub{event: shop.CatalogEvent{Revision: 7, Lease: "old"}}
	failed := &invalidatorStub{err: errors.New("redis unavailable")}
	stop := startTestWorker(t, NewWorker(events, failed, quietLog()))
	eventually(t, func() bool { events.mu.Lock(); defer events.mu.Unlock(); return events.retried == 1 })
	stop()
	events.mu.Lock()
	if events.completed != 0 || events.event.Revision != 7 || time.Until(events.next) < 59*time.Second {
		t.Fatal("failed invalidation was acknowledged or retried eagerly")
	}
	events.next = time.Time{}
	events.mu.Unlock()
	// A replacement process recovers the durable event even if the original
	// process crashed after commit and before it could emit the wake hint.
	stop = startTestWorker(t, NewWorker(events, &invalidatorStub{}, quietLog()))
	defer stop()
	eventually(t, func() bool { events.mu.Lock(); defer events.mu.Unlock(); return events.completed == 1 })
}
