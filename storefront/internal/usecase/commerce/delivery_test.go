package commerce

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

type dispatchRepo struct {
	merchandisingRepo
	order shop.Order
}

func (r *dispatchRepo) Order(context.Context, string, bool) (shop.Order, error) {
	return r.order, nil
}

func (r *dispatchRepo) SaveOrder(_ context.Context, order shop.Order) error {
	r.order = order
	return nil
}

func TestDispatchDetailsAreIndependentlyOptional(t *testing.T) {
	for _, role := range []string{"admin", "seller"} {
		for _, kind := range []string{"", "shipping", "courier", "pickup"} {
			for _, shipment := range []shop.Shipment{
				{},
				{Carrier: "   ", TrackingCode: "   "},
				{Carrier: " پست "},
				{TrackingCode: " ABC123 "},
				{Note: "یادداشت اختیاری"},
				{Carrier: " پست ", TrackingCode: " ABC123 ", Note: "یادداشت"},
			} {
				t.Run(role+"/"+kind+"/"+shipment.Carrier+shipment.TrackingCode+shipment.Note, func(t *testing.T) {
					r := &dispatchRepo{order: shop.Order{ID: "order", Status: "processing", PaymentStatus: "paid", Quote: shop.Quote{Delivery: shop.DeliveryQuote{Kind: kind}}}}
					s := New(r, merchandisingPayments{}, "https://shop.example")
					u := shop.User{ID: "manager", Role: role}
					if err := s.ShipOrder(t.Context(), u, "order", shipment); err != nil {
						t.Fatalf("optional details blocked dispatch: %v", err)
					}
					want := "shipped"
					if kind == "pickup" {
						want = "ready_for_pickup"
					}
					if r.order.Status != want || r.order.Shipment.ShippedAt.IsZero() || r.order.Shipment.Carrier != strings.TrimSpace(shipment.Carrier) || r.order.Shipment.TrackingCode != strings.TrimSpace(shipment.TrackingCode) || r.order.Shipment.Note != shipment.Note {
						t.Fatalf("dispatch lost status or optional details: %+v", r.order)
					}
					if err := s.UpdateOrder(t.Context(), u, "order", "completed"); err != nil || r.order.Status != "completed" {
						t.Fatalf("delivery required additional details: %v", err)
					}
				})
			}
		}
	}
}

func TestOptionalDispatchDetailsPreserveOrderGuards(t *testing.T) {
	for _, tc := range []struct {
		name, role, status, payment string
		shipment                    shop.Shipment
		want                        error
	}{
		{name: "customer", role: "customer", status: "processing", payment: "paid", want: shop.ErrForbidden},
		{name: "unpaid", role: "admin", status: "processing", payment: "pending", want: shop.ErrConflict},
		{name: "already shipped", role: "admin", status: "shipped", payment: "paid", want: shop.ErrConflict},
		{name: "carrier limit", role: "admin", status: "processing", payment: "paid", shipment: shop.Shipment{Carrier: strings.Repeat("a", 101)}, want: shop.ErrInvalid},
		{name: "tracking limit", role: "admin", status: "processing", payment: "paid", shipment: shop.Shipment{TrackingCode: strings.Repeat("a", 101)}, want: shop.ErrInvalid},
		{name: "note limit", role: "admin", status: "processing", payment: "paid", shipment: shop.Shipment{Note: strings.Repeat("a", 2001)}, want: shop.ErrInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &dispatchRepo{order: shop.Order{ID: "order", Status: tc.status, PaymentStatus: tc.payment}}
			s := New(r, merchandisingPayments{}, "https://shop.example")
			if err := s.ShipOrder(t.Context(), shop.User{ID: "user", Role: tc.role}, "order", tc.shipment); !errors.Is(err, tc.want) {
				t.Fatalf("guard: got %v, want %v", err, tc.want)
			}
			if r.order.Status != tc.status || !r.order.Shipment.ShippedAt.IsZero() {
				t.Fatal("rejected dispatch changed the order")
			}
		})
	}
}
