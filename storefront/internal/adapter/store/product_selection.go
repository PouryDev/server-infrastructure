package store

import (
	"context"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

// ProductsByIDs resolves only a bounded cart/wishlist selection. Current price
// and stock are loaded together, rather than issuing a product query per item.
func (s *Store) ProductsByIDs(ctx context.Context, ids []string) ([]shop.Product, error) {
	if len(ids) > 100 {
		return nil, shop.ErrInvalid
	}
	if len(ids) == 0 {
		return []shop.Product{}, nil
	}
	products, err := list[shop.Product](ctx, s, "SELECT data FROM shop_products WHERE id=ANY($1::text[])", ids)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.Querier(ctx).Query(ctx, "SELECT id,price,stock FROM shop_variants WHERE product_id=ANY($1::text[])", ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type state struct {
		price int64
		stock int
	}
	variants := map[string]state{}
	for rows.Next() {
		var id string
		var v state
		if err = rows.Scan(&id, &v.price, &v.stock); err != nil {
			return nil, err
		}
		variants[id] = v
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	byID := make(map[string]shop.Product, len(products))
	for _, p := range products {
		for i, v := range p.Variants {
			if current, ok := variants[v.ID]; ok {
				p.Variants[i].Price, p.Variants[i].Stock = current.price, current.stock
			} else {
				p.Variants[i].Stock = 0
			}
		}
		byID[p.ID] = p
	}
	out := make([]shop.Product, 0, len(products))
	for _, id := range ids {
		if p, ok := byID[id]; ok {
			out = append(out, p)
		}
	}
	return out, nil
}
