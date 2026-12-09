package commerce_test

import (
	"context"
	"errors"
	"testing"

	contract "github.com/PouryDev/storefront/internal/domain/commercecontract"
	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/PouryDev/storefront/internal/usecase/commerce"
)

type assistantRepo struct {
	commerce.Repository
	products []shop.Product
}

func (r *assistantRepo) Settings(context.Context, bool) (shop.Settings, error) {
	return shop.Settings{Name: "فروشگاه"}, nil
}
func (r *assistantRepo) Product(_ context.Context, id string) (shop.Product, error) {
	for _, p := range r.products {
		if p.ID == id {
			return p, nil
		}
	}
	return shop.Product{}, shop.ErrNotFound
}
func (r *assistantRepo) ProductsByIDs(_ context.Context, ids []string) ([]shop.Product, error) {
	out := []shop.Product{}
	seen := map[string]bool{}
	for _, id := range ids {
		for _, p := range r.products {
			if p.ID == id && !seen[id] {
				out = append(out, p)
				seen[id] = true
			}
		}
	}
	return out, nil
}
func (r *assistantRepo) AssistantCatalogPage(_ context.Context, cursor string, limit int) ([]shop.Product, string, error) {
	out := []shop.Product{}
	for _, p := range r.products {
		if p.ID > cursor && p.Active {
			out = append(out, p)
		}
	}
	next := ""
	if len(out) > limit {
		out = out[:limit]
		next = out[len(out)-1].ID
	}
	return out, next, nil
}

func assistantProducts() []shop.Product {
	return []shop.Product{
		{ID: "a", Slug: "cup", Name: "فنجان", Active: true, Image: "/media/cup", ComplementProductIDs: []string{"b", "c"}, Attributes: []shop.ProductAttribute{{ID: "design", Name: "طرح", Options: []shop.AttributeOption{{ID: "rose", Value: "گل"}}}}, Variants: []shop.Variant{{ID: "a-rose", Attributes: map[string]string{"design": "rose"}, Price: 150000, Stock: 2}}},
		{ID: "b", Slug: "saucer", Name: "نعلبکی", Active: true, Variants: []shop.Variant{{ID: "b-one", Name: "پیش‌فرض", Price: 50000, Stock: 1}}},
		{ID: "c", Slug: "spoon", Name: "قاشق", Active: true, Variants: []shop.Variant{{ID: "c-one", Price: 50000, Stock: 0}}},
	}
}

func TestAssistantCatalogUsesWholeKeysetAndAuthoritativeLabels(t *testing.T) {
	repo := &assistantRepo{products: assistantProducts()}
	svc := commerce.New(repo, nil, "http://store.localhost")
	page, err := svc.AssistantCatalog(t.Context(), "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Products) != 1 || page.NextCursor != "a" || page.Products[0].Currency != "IRR" || page.Products[0].Variants[0].Title != "طرح: گل" || page.Products[0].Variants[0].Attributes["طرح"] != "گل" || page.Products[0].Images[0].URL != "http://store.localhost/media/cup" {
		t.Fatalf("unexpected catalog: %+v", page)
	}
	next, err := svc.AssistantCatalog(t.Context(), page.NextCursor, 100)
	if err != nil || len(next.Products) != 2 || next.NextCursor != "" {
		t.Fatalf("second page: %+v %v", next, err)
	}
	complements, err := svc.AssistantComplements(t.Context(), "a")
	if err != nil || len(complements.Products) != 1 || complements.Products[0].ID != "b" {
		t.Fatalf("unavailable or uncurated complement: %+v %v", complements, err)
	}
	complements, err = svc.AssistantComplements(t.Context(), "b")
	if err != nil || len(complements.Products) != 0 {
		t.Fatalf("invented complement: %+v %v", complements, err)
	}
}

func TestAssistantGuestQuoteRevalidatesPricesStockAndVariantOwnership(t *testing.T) {
	repo := &assistantRepo{products: assistantProducts()}
	svc := commerce.New(repo, nil, "http://store.localhost")
	req := contract.CartRequest{CustomerRef: "opaque-guest-conversation", Lines: []contract.Line{{ProductID: "a", VariantID: "a-rose", Quantity: 2}}}
	q, err := svc.AssistantQuote(t.Context(), req)
	if err != nil || q.Subtotal != 300000 || q.Total != 300000 || len(q.Warnings) == 0 {
		t.Fatalf("guest quote: %+v %v", q, err)
	}
	repo.products[0].Variants[0].Price = 200000
	q, err = svc.AssistantQuote(t.Context(), req)
	if err != nil || q.Subtotal != 400000 {
		t.Fatalf("stale price accepted: %+v %v", q, err)
	}
	repo.products[0].Variants[0].Stock = 1
	if _, err = svc.AssistantQuote(t.Context(), req); !errors.Is(err, shop.ErrConflict) {
		t.Fatal("stale stock accepted", err)
	}
	req.Lines[0].VariantID = "b-one"
	if _, err = svc.AssistantQuote(t.Context(), req); !errors.Is(err, shop.ErrNotFound) {
		t.Fatal("cross-product variant accepted", err)
	}
	req.Lines[0] = contract.Line{ProductID: "b", VariantID: "b-one", Quantity: 1}
	req.Lines = append(req.Lines, req.Lines[0])
	if _, err = svc.AssistantQuote(t.Context(), req); !errors.Is(err, shop.ErrInvalid) {
		t.Fatal("duplicate stock accepted", err)
	}
	req.Lines = nil
	q, err = svc.AssistantQuote(t.Context(), req)
	if err != nil || len(q.Lines) != 0 || q.Total != 0 {
		t.Fatalf("empty guest cart: %+v %v", q, err)
	}
}
