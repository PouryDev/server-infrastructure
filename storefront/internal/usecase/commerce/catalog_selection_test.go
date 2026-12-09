package commerce

import (
	"context"
	"strings"
	"testing"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

type selectionRepository struct {
	*merchandisingRepo
	selected []string
	preview  shop.Collection
}

func (r *selectionRepository) Products(context.Context) ([]shop.Product, error) {
	panic("full catalog must not be loaded")
}
func (r *selectionRepository) ProductsByIDs(_ context.Context, ids []string) ([]shop.Product, error) {
	r.selected = ids
	return []shop.Product{{ID: "active", Active: true}, {ID: "private", Active: false}}, nil
}
func (r *selectionRepository) ValidateCollectionProducts(_ context.Context, ids []string) error {
	r.selected = ids
	return nil
}
func (r *selectionRepository) CatalogFacets(context.Context) (shop.CatalogFacets, int64, error) {
	return shop.CatalogFacets{Tags: []string{"گرم"}}, 1, nil
}
func (r *selectionRepository) PreviewCollection(_ context.Context, c shop.Collection, _ int) (shop.CollectionPage, error) {
	r.preview = c
	return shop.CollectionPage{Collection: c, Products: []shop.ProductCard{}, Total: 501}, nil
}

func TestScopedProductResolutionNeverLoadsCatalog(t *testing.T) {
	_, base := merchandisingFixture()
	r := &selectionRepository{merchandisingRepo: base}
	s := New(r, nil, "https://store.example")
	products, err := s.ProductsByIDs(t.Context(), []string{"active", "active", "private"})
	if err != nil || len(products) != 1 || len(r.selected) != 2 || products[0].Variants == nil || products[0].Tags == nil {
		t.Fatalf("selection: %+v %v", products, err)
	}
	if _, err = s.ProductsByIDs(t.Context(), strings.Split(strings.Repeat("p,", 100)+"p", ",")); err == nil {
		t.Fatal("accepted an unbounded selection")
	}
}

func TestSellerPickerResolvesDraftNamesBeyondCurrentPageWithAuthorization(t *testing.T) {
	_, base := merchandisingFixture()
	r := &selectionRepository{merchandisingRepo: base}
	s := New(r, nil, "https://store.example")
	if _, err := s.ManagementProductSelection(t.Context(), shop.User{Role: "customer"}, []string{"private"}); err != shop.ErrForbidden {
		t.Fatal("customer could resolve draft picker products", err)
	}
	products, err := s.ManagementProductSelection(t.Context(), shop.User{Role: "seller"}, []string{"private", "active", "private"})
	if err != nil || len(products) != 2 || len(r.selected) != 2 || products[1].ID != "private" || products[1].Active {
		t.Fatalf("seller draft selection: %+v %v", products, err)
	}
	if _, err = s.ManagementProductSelection(t.Context(), shop.User{Role: "seller"}, make([]string, 101)); err != shop.ErrInvalid {
		t.Fatal("unbounded picker selection accepted", err)
	}
}

func TestAutomaticCollectionAndPreviewAvoidFullCatalog(t *testing.T) {
	_, base := merchandisingFixture()
	r := &selectionRepository{merchandisingRepo: base}
	s := New(r, nil, "https://store.example")
	u := shop.User{ID: "seller", Role: "seller"}
	c := shop.Collection{Slug: "winter", Name: "زمستان", Active: true, Mode: "automatic", Rule: shop.CollectionRule{Tags: []string{"  گرم  "}, Match: "all"}}
	saved, revision, err := s.SaveCollection(t.Context(), u, 4, c)
	if err != nil || revision != 5 || len(r.selected) != 0 || saved.Rule.Tags[0] != "گرم" {
		t.Fatalf("automatic save: %+v %d %v", saved, revision, err)
	}
	c.ID, c.Name, c.Slug = "", "", ""
	page, err := s.PreviewCollection(t.Context(), u, c)
	if err != nil || page.Total != 501 || r.preview.Rule.Tags[0] != "گرم" || len(base.settings.Collections) != 1 {
		t.Fatalf("preview mutated settings or failed: %+v %v", page, err)
	}
	base.settings.Modules["collections"] = false
	if _, err = s.PreviewCollection(t.Context(), u, c); err != shop.ErrForbidden {
		t.Fatal("preview bypassed disabled collection module")
	}
	if _, err = s.CatalogFacets(t.Context(), shop.User{ID: "customer", Role: "customer"}); err != shop.ErrForbidden {
		t.Fatal("customer accessed seller facets")
	}
}
