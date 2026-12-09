package catalog

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

type taxonomyStub struct {
	*sourceStub
	reads atomic.Int64
}

func (f *taxonomyStub) CatalogTaxonomy(context.Context) (shop.Taxonomy, int64, error) {
	f.reads.Add(1)
	name := "نام قبلی"
	if f.revision.Load() > 1 {
		name = "نام تازه"
	}
	return shop.Taxonomy{Categories: []shop.Category{{ID: "stable", Name: name}}, Brands: []shop.Brand{}, Revision: f.revision.Load()}, f.revision.Load(), nil
}

func TestTaxonomyCacheReusesNavigationAndInvalidatesRenames(t *testing.T) {
	source := &taxonomyStub{sourceStub: &sourceStub{}}
	source.revision.Store(1)
	cache := newCacheStub()
	service := New(source, cache, quietLog())
	for range 5 {
		out, err := service.Taxonomy(t.Context())
		if err != nil || out.Categories[0].Name != "نام قبلی" || out.Brands == nil {
			t.Fatalf("navigation: %+v %v", out, err)
		}
		out.Categories[0].Name = "caller mutation"
	}
	if source.reads.Load() != 1 {
		t.Fatal("warm taxonomy reloaded the database")
	}
	source.revision.Store(2)
	if err := service.Invalidate(t.Context(), 2); err != nil {
		t.Fatal(err)
	}
	out, err := service.Taxonomy(t.Context())
	if err != nil || out.Categories[0].Name != "نام تازه" || source.reads.Load() != 2 {
		t.Fatalf("rename invalidation: %+v %v", out, err)
	}
	cache.err = errors.New("redis unavailable")
	out, err = service.Taxonomy(t.Context())
	if err != nil || out.Categories[0].ID != "stable" || source.reads.Load() != 3 {
		t.Fatalf("database fallback: %+v %v", out, err)
	}
}
