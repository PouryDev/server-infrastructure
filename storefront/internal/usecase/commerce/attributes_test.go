package commerce_test

import (
	"context"
	"errors"
	"github.com/PouryDev/storefront/internal/adapter/payments"
	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/PouryDev/storefront/internal/usecase/commerce"
	"testing"
)

type attributeRepo struct {
	gatewayRepo
	product shop.Product
}

func (r *attributeRepo) Product(_ context.Context, id string) (shop.Product, error) {
	if r.product.ID != id {
		return shop.Product{}, shop.ErrNotFound
	}
	return r.product, nil
}
func (r *attributeRepo) Campaigns(context.Context, bool) ([]shop.Discount, error) { return nil, nil }
func TestDynamicCartQuoteUsesIndependentStockPriceAndServerDerivedLabels(t *testing.T) {
	r := &attributeRepo{gatewayRepo: gatewayRepo{settings: shop.Settings{Name: "Store", Gateways: []shop.Gateway{{ID: "zibal", Enabled: true, Credential: "merchant", Policy: shop.BNPLPolicy{Mode: "whitelist", Variants: []string{"rose"}}}}}}, product: shop.Product{ID: "p", Slug: "p", Name: "تابلو", Active: true, Attributes: []shop.ProductAttribute{{ID: "design", Name: "طرح", Options: []shop.AttributeOption{{ID: "rose", Value: "گل"}, {ID: "sea", Value: "دریا"}}}}, Variants: []shop.Variant{{ID: "rose", Name: "stale display", Price: 40000, Stock: 2, Attributes: map[string]string{"design": "rose"}}, {ID: "sea", Price: 70000, Stock: 1, Attributes: map[string]string{"design": "sea"}}}}}
	s := commerce.New(r, payments.New(false, "https://shop.example"), "https://shop.example")
	q, err := s.Quote(t.Context(), shop.User{}, []shop.CartLine{{ProductID: "p", VariantID: "rose", Quantity: 2}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if q.Subtotal != 80000 || q.Lines[0].Variant != "طرح: گل" || len(q.Gateways) != 1 {
		t.Fatal(q)
	}
	q, err = s.Quote(t.Context(), shop.User{}, []shop.CartLine{{ProductID: "p", VariantID: "sea", Quantity: 1}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if q.Subtotal != 70000 || len(q.Gateways) != 0 {
		t.Fatal("wrong combination price or restricted gateway exposed", q)
	}
	_, err = s.Quote(t.Context(), shop.User{}, []shop.CartLine{{ProductID: "p", VariantID: "sea", Quantity: 2}}, "")
	if !errors.Is(err, shop.ErrInvalid) {
		t.Fatal("insufficient combination stock accepted", err)
	}
	_, err = s.Quote(t.Context(), shop.User{}, []shop.CartLine{{ProductID: "p", VariantID: "foreign", Quantity: 1}}, "")
	if !errors.Is(err, shop.ErrNotFound) {
		t.Fatal("foreign variant accepted", err)
	}
}
