package commerce

import (
	"context"
	"fmt"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

type collectionProjectionStore interface {
	ValidateCollectionProducts(context.Context, []string) error
	PreviewCollection(context.Context, shop.Collection, int) (shop.CollectionPage, error)
	CatalogFacets(context.Context) (shop.CatalogFacets, int64, error)
}

func (s *Service) validateCollectionProducts(ctx context.Context, c shop.Collection) error {
	if c.Mode == "automatic" || len(c.ProductIDs) == 0 {
		return nil
	}
	if repo, ok := s.repo.(interface {
		ValidateCollectionProducts(context.Context, []string) error
	}); ok {
		return repo.ValidateCollectionProducts(ctx, c.ProductIDs)
	}
	products, err := s.Products(ctx)
	if err != nil {
		return err
	}
	known := map[string]bool{}
	for _, p := range products {
		known[p.ID] = true
	}
	for _, id := range c.ProductIDs {
		if !known[id] {
			return fmt.Errorf("%w: یکی از محصولات کالکشن وجود ندارد", shop.ErrInvalid)
		}
	}
	return nil
}

func (s *Service) PreviewCollection(ctx context.Context, u shop.User, c shop.Collection) (shop.CollectionPage, error) {
	if !u.CanManage() {
		return shop.CollectionPage{}, shop.ErrForbidden
	}
	settings, err := s.Settings(ctx)
	if err != nil {
		return shop.CollectionPage{}, err
	}
	if !settings.Modules["collections"] {
		return shop.CollectionPage{}, shop.ErrForbidden
	}
	// Preview is usable before a seller has entered the title and URL.
	if c.ID == "" {
		c.ID = "preview"
	}
	if c.Slug == "" {
		c.Slug = "preview"
	}
	if c.Name == "" {
		c.Name = "پیش‌نمایش"
	}
	if err = c.Validate(); err != nil {
		return shop.CollectionPage{}, err
	}
	c = c.Normalized()
	if err = s.validateCollectionProducts(ctx, c); err != nil {
		return shop.CollectionPage{}, err
	}
	repo, ok := s.repo.(collectionProjectionStore)
	if !ok {
		return shop.CollectionPage{}, shop.ErrNotFound
	}
	return repo.PreviewCollection(ctx, c, 12)
}

func (s *Service) CatalogFacets(ctx context.Context, u shop.User) (shop.CatalogFacets, error) {
	if !u.CanManage() {
		return shop.CatalogFacets{}, shop.ErrForbidden
	}
	repo, ok := s.repo.(collectionProjectionStore)
	if !ok {
		return shop.CatalogFacets{}, shop.ErrNotFound
	}
	facets, _, err := repo.CatalogFacets(ctx)
	return facets, err
}
