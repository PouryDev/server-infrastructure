package commerce

import (
	"context"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

type productSelectionStore interface {
	ProductsByIDs(context.Context, []string) ([]shop.Product, error)
}

// ManagementProductSelection resolves named picker selections independently of
// seller list pagination, retaining draft products already selected by a seller.
func (s *Service) ManagementProductSelection(ctx context.Context, u shop.User, raw []string) ([]shop.Product, error) {
	if !u.CanManage() {
		return nil, shop.ErrForbidden
	}
	if len(raw) > 100 {
		return nil, shop.ErrInvalid
	}
	ids, err := shop.WishlistIDs(raw)
	if err != nil {
		return nil, err
	}
	var products []shop.Product
	if repo, ok := s.repo.(productSelectionStore); ok {
		products, err = repo.ProductsByIDs(ctx, ids)
	} else {
		for _, id := range ids {
			p, e := s.repo.Product(ctx, id)
			if e == shop.ErrNotFound {
				continue
			}
			if e != nil {
				return nil, e
			}
			products = append(products, p)
		}
	}
	if err != nil {
		return nil, err
	}
	if products == nil {
		products = []shop.Product{}
	}
	for i := range products {
		products[i] = catalogProduct(products[i])
	}
	return products, nil
}

// ProductsByIDs is a bounded resolver for carts and saved products, independent
// of catalog pagination. It always returns current transactional prices/stock.
func (s *Service) ProductsByIDs(ctx context.Context, raw []string) ([]shop.Product, error) {
	if len(raw) > 100 {
		return nil, shop.ErrInvalid
	}
	ids, err := shop.WishlistIDs(raw)
	if err != nil {
		return nil, err
	}
	var products []shop.Product
	if repo, ok := s.repo.(productSelectionStore); ok {
		products, err = repo.ProductsByIDs(ctx, ids)
	} else {
		// Compatibility for alternate repositories; production uses the batch
		// implementation above and never loads the full catalog here.
		for _, id := range ids {
			p, e := s.repo.Product(ctx, id)
			if e == shop.ErrNotFound {
				continue
			}
			if e != nil {
				return nil, e
			}
			products = append(products, p)
		}
	}
	if err != nil {
		return nil, err
	}
	out := make([]shop.Product, 0, len(products))
	for _, p := range products {
		if p.Active {
			out = append(out, catalogProduct(p))
		}
	}
	return out, nil
}
