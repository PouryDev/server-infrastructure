package commerce

import (
	"context"
	"strings"

	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/google/uuid"
)

type taxonomyStore interface {
	Categories(context.Context) ([]shop.Category, error)
	Brands(context.Context) ([]shop.Brand, error)
	SaveCategory(context.Context, shop.Category) (shop.Category, error)
	SaveBrand(context.Context, shop.Brand) (shop.Brand, error)
	DeleteCategory(context.Context, string, int) error
	DeleteBrand(context.Context, string, int) error
	CatalogTaxonomy(context.Context) (shop.Taxonomy, int64, error)
}

func (s *Service) Categories(ctx context.Context, u shop.User) ([]shop.Category, error) {
	if !u.CanManage() {
		return nil, shop.ErrForbidden
	}
	r, ok := s.repo.(taxonomyStore)
	if !ok {
		return nil, shop.ErrNotFound
	}
	return r.Categories(ctx)
}

func (s *Service) Brands(ctx context.Context, u shop.User) ([]shop.Brand, error) {
	if !u.CanManage() {
		return nil, shop.ErrForbidden
	}
	r, ok := s.repo.(taxonomyStore)
	if !ok {
		return nil, shop.ErrNotFound
	}
	return r.Brands(ctx)
}

func (s *Service) CatalogTaxonomy(ctx context.Context) (shop.Taxonomy, error) {
	r, ok := s.repo.(taxonomyStore)
	if !ok {
		return shop.Taxonomy{Categories: []shop.Category{}, Brands: []shop.Brand{}}, nil
	}
	out, _, err := r.CatalogTaxonomy(ctx)
	return out, err
}

func (s *Service) SaveCategory(ctx context.Context, u shop.User, c shop.Category) (shop.Category, error) {
	if !u.CanManage() {
		return c, shop.ErrForbidden
	}
	if c.ID == "" {
		c.ID = uuid.NewString()
	}
	c.Name, c.Slug = strings.TrimSpace(c.Name), strings.TrimSpace(c.Slug)
	if c.Revision < 0 {
		return c, shop.ErrInvalid
	}
	if err := c.Validate(); err != nil {
		return c, err
	}
	r, ok := s.repo.(taxonomyStore)
	if !ok {
		return c, shop.ErrNotFound
	}
	err := s.repo.Atomic(ctx, func(ctx context.Context) error {
		var err error
		c, err = r.SaveCategory(ctx, c)
		if err != nil {
			return err
		}
		return s.repo.Audit(ctx, u.ID, "category.save", c.ID)
	})
	return c, err
}

func (s *Service) SaveBrand(ctx context.Context, u shop.User, b shop.Brand) (shop.Brand, error) {
	if !u.CanManage() {
		return b, shop.ErrForbidden
	}
	if b.ID == "" {
		b.ID = uuid.NewString()
	}
	b.Name, b.Slug = strings.TrimSpace(b.Name), strings.TrimSpace(b.Slug)
	if b.Revision < 0 {
		return b, shop.ErrInvalid
	}
	if err := b.Validate(); err != nil {
		return b, err
	}
	r, ok := s.repo.(taxonomyStore)
	if !ok {
		return b, shop.ErrNotFound
	}
	err := s.repo.Atomic(ctx, func(ctx context.Context) error {
		var err error
		b, err = r.SaveBrand(ctx, b)
		if err != nil {
			return err
		}
		return s.repo.Audit(ctx, u.ID, "brand.save", b.ID)
	})
	return b, err
}

func (s *Service) DeleteTaxonomy(ctx context.Context, u shop.User, kind, id string, revision int) error {
	if !u.CanManage() {
		return shop.ErrForbidden
	}
	if id == "" || len(id) > 100 || revision < 1 || kind != "category" && kind != "brand" {
		return shop.ErrInvalid
	}
	r, ok := s.repo.(taxonomyStore)
	if !ok {
		return shop.ErrNotFound
	}
	return s.repo.Atomic(ctx, func(ctx context.Context) error {
		var err error
		if kind == "category" {
			err = r.DeleteCategory(ctx, id, revision)
		} else {
			err = r.DeleteBrand(ctx, id, revision)
		}
		if err != nil {
			return err
		}
		return s.repo.Audit(ctx, u.ID, kind+".delete", id)
	})
}
