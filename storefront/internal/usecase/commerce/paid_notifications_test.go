package commerce

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

type verificationTxKey struct{}
type verifiedNotificationRepo struct {
	Repository
	mu                   sync.Mutex
	order                shop.Order
	audits, enqueued     int
	auditErr, enqueueErr error
}

func (r *verifiedNotificationRepo) Atomic(ctx context.Context, fn func(context.Context) error) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	before, audits, queued := r.order, r.audits, r.enqueued
	err := fn(context.WithValue(ctx, verificationTxKey{}, true))
	if err != nil {
		r.order, r.audits, r.enqueued = before, audits, queued
	}
	return err
}
func (r *verifiedNotificationRepo) Order(ctx context.Context, _ string, lock bool) (shop.Order, error) {
	if ctx.Value(verificationTxKey{}) != true {
		r.mu.Lock()
		defer r.mu.Unlock()
	}
	if lock && ctx.Value(verificationTxKey{}) != true {
		return shop.Order{}, errors.New("locked order read outside transaction")
	}
	return r.order, nil
}
func (r *verifiedNotificationRepo) SaveOrder(ctx context.Context, order shop.Order) error {
	if ctx.Value(verificationTxKey{}) != true {
		return errors.New("paid write outside transaction")
	}
	r.order = order
	return nil
}
func (r *verifiedNotificationRepo) Audit(ctx context.Context, actor, action, _ string) error {
	if r.auditErr != nil {
		return r.auditErr
	}
	if ctx.Value(verificationTxKey{}) != true || actor != "gateway" || action != "payment.verified" || r.order.PaymentStatus != "paid" {
		return errors.New("gateway audit outside paid transaction")
	}
	r.audits++
	return nil
}
func (r *verifiedNotificationRepo) EnqueuePaidOrderNotification(ctx context.Context, order shop.Order) error {
	if r.enqueueErr != nil {
		return r.enqueueErr
	}
	if ctx.Value(verificationTxKey{}) != true || !shop.PaidOrderNotificationEligible(order) || r.order.PaymentStatus != "paid" || r.audits == 0 {
		return errors.New("notification before paid write/audit")
	}
	r.enqueued++
	return nil
}

type verifiedRegistry struct{ provider *verifiedProvider }

func (r verifiedRegistry) Provider(id string) (PaymentProvider, bool) {
	return r.provider, id == "zibal"
}

type verifiedProvider struct {
	merchandisingProvider
	calls  int
	config shop.Gateway
	ref    string
	err    error
	after  func()
}

func (p *verifiedProvider) Verify(_ context.Context, config shop.Gateway, _ shop.Order) (string, error) {
	p.config = config
	p.calls++
	if p.after != nil {
		p.after()
	}
	return p.ref, p.err
}

func TestVerifiedPaymentEnqueuesAtomicallyAndDuplicateCallbackDoesNothing(t *testing.T) {
	r := &verifiedNotificationRepo{order: shop.Order{ID: "order", Gateway: "zibal", Authority: "authority", PaymentStatus: "pending", Status: "awaiting_payment", Quote: shop.Quote{Total: 100000}}}
	p := &verifiedProvider{ref: "bank-reference"}
	s := New(r, verifiedRegistry{p}, "https://shop.example")
	for range 3 {
		order, err := s.Verify(t.Context(), "order")
		if err != nil || order.PaymentStatus != "paid" || order.Reference != p.ref {
			t.Fatalf("payment verify failed: %v", err)
		}
	}
	if r.audits != 1 || r.enqueued != 1 || p.calls != 1 {
		t.Fatalf("duplicate callback repeated effects: audit=%d queue=%d gateway=%d", r.audits, r.enqueued, p.calls)
	}
}

func TestUnverifiedAndRolledBackPaymentsNeverEnqueue(t *testing.T) {
	failure := errors.New("failure")
	for _, tc := range []struct {
		name    string
		mutate  func(*verifiedNotificationRepo, *verifiedProvider)
		wantErr bool
	}{
		{"gateway rejected", func(_ *verifiedNotificationRepo, p *verifiedProvider) { p.err = failure }, true},
		{"gateway pending", func(_ *verifiedNotificationRepo, p *verifiedProvider) { p.err = shop.ErrConflict }, true},
		{"empty reference", func(_ *verifiedNotificationRepo, p *verifiedProvider) { p.ref = " " }, true},
		{"no authority", func(r *verifiedNotificationRepo, _ *verifiedProvider) { r.order.Authority = "" }, true},
		{"canceled", func(r *verifiedNotificationRepo, _ *verifiedProvider) { r.order.PaymentStatus = "canceled" }, true},
		{"failed", func(r *verifiedNotificationRepo, _ *verifiedProvider) { r.order.PaymentStatus = "failed" }, true},
		{"refunded", func(r *verifiedNotificationRepo, _ *verifiedProvider) { r.order.PaymentStatus = "refunded" }, true},
		{"audit rollback", func(r *verifiedNotificationRepo, _ *verifiedProvider) { r.auditErr = failure }, true},
		{"queue rollback", func(r *verifiedNotificationRepo, _ *verifiedProvider) { r.enqueueErr = failure }, true},
		{"historical paid", func(r *verifiedNotificationRepo, _ *verifiedProvider) {
			r.order.PaymentStatus = "paid"
			r.order.Reference = "old"
		}, false},
		{"free order", func(r *verifiedNotificationRepo, _ *verifiedProvider) {
			r.order.PaymentStatus = "paid"
			r.order.Gateway = "free"
			r.order.Quote.Total = 0
		}, false},
		{"canceled during verification", func(r *verifiedNotificationRepo, p *verifiedProvider) {
			p.after = func() { r.order.PaymentStatus = "canceled" }
		}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &verifiedNotificationRepo{order: shop.Order{ID: "order", Gateway: "zibal", Authority: "authority", PaymentStatus: "pending", Status: "awaiting_payment", Quote: shop.Quote{Total: 100000}}}
			p := &verifiedProvider{ref: "bank-reference"}
			tc.mutate(r, p)
			before := r.order.PaymentStatus
			s := New(r, verifiedRegistry{p}, "https://shop.example")
			_, err := s.Verify(t.Context(), "order")
			if (err != nil) != tc.wantErr {
				t.Fatalf("unexpected verification outcome: %v", err)
			}
			if r.audits != 0 || r.enqueued != 0 {
				t.Fatal("unverified/rolled back payment produced notification effects")
			}
			if tc.name != "canceled during verification" && r.order.PaymentStatus != before {
				t.Fatal("failed verification committed a paid order")
			}
		})
	}
}

func TestRemovedGatewayConfigurationDoesNotBreakPendingPaymentVerification(t *testing.T) {
	// No settings implementation exists: verification must use the saved order
	// descriptor even after its gateway is removed from current store settings.
	snapshot := shop.Gateway{ID: "zibal", Credential: "old-merchant", Enabled: true}
	r := &verifiedNotificationRepo{order: shop.Order{ID: "pending", Gateway: "zibal", GatewayConfig: snapshot, Authority: "authority", PaymentStatus: "pending", Status: "awaiting_payment", Quote: shop.Quote{Total: 100000}}}
	provider := &verifiedProvider{ref: "reference"}
	s := New(r, verifiedRegistry{provider}, "https://shop.example")
	order, err := s.Verify(t.Context(), "pending")
	if err != nil || order.PaymentStatus != "paid" || provider.config.Credential != "old-merchant" {
		t.Fatal("pending verification lost saved gateway", err)
	}
}
