package commerce

import (
	"context"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

func (s *Service) ManagementProductsPage(ctx context.Context, u shop.User, q shop.ManagementQuery) (shop.ManagementProductsPage, error) {
	if !u.CanManage() {
		return shop.ManagementProductsPage{}, shop.ErrForbidden
	}
	q, err := q.Normalized("products")
	if err != nil {
		return shop.ManagementProductsPage{}, err
	}
	r, ok := s.repo.(interface {
		ManagementProductsPage(context.Context, shop.ManagementQuery) (shop.ManagementProductsPage, error)
	})
	if !ok {
		return shop.ManagementProductsPage{}, shop.ErrNotFound
	}
	out, err := r.ManagementProductsPage(ctx, q)
	for i := range out.Products {
		out.Products[i] = catalogProduct(out.Products[i])
	}
	return out, err
}

func (s *Service) ManagementOrdersPage(ctx context.Context, u shop.User, q shop.ManagementQuery) (shop.ManagementOrdersPage, error) {
	if !u.CanManage() {
		return shop.ManagementOrdersPage{}, shop.ErrForbidden
	}
	q, err := q.Normalized("orders")
	if err != nil {
		return shop.ManagementOrdersPage{}, err
	}
	r, ok := s.repo.(interface {
		ManagementOrdersPage(context.Context, shop.ManagementQuery) (shop.ManagementOrdersPage, error)
	})
	if !ok {
		return shop.ManagementOrdersPage{}, shop.ErrNotFound
	}
	return r.ManagementOrdersPage(ctx, q)
}
