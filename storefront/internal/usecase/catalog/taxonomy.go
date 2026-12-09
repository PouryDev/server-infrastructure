package catalog

import (
	"context"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

type taxonomySource interface {
	CatalogTaxonomy(context.Context) (shop.Taxonomy, int64, error)
}

// Taxonomy caches the public, managed navigation data with the same durable
// generation as product cards. Renames and visibility changes invalidate it.
func (s *Service) Taxonomy(ctx context.Context) (shop.Taxonomy, error) {
	source, ok := s.source.(taxonomySource)
	if !ok {
		return shop.Taxonomy{Categories: []shop.Category{}, Brands: []shop.Brand{}}, nil
	}
	v, err := remember(ctx, s, "taxonomy", func(ctx context.Context) (snapshot[shop.Taxonomy], error) {
		value, revision, err := source.CatalogTaxonomy(ctx)
		return snapshot[shop.Taxonomy]{Value: value, Revision: revision}, err
	})
	return v.Value, err
}
