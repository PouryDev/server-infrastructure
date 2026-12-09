package store

import (
	"context"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

// CustomerFilteredOrderPage applies filters before pagination and always scopes
// the query to the authenticated owner, including seller/admin customer views.
func (s *Store) CustomerFilteredOrderPage(ctx context.Context, user string, offset, limit int, status string) ([]shop.Order, error) {
	const query = `SELECT data FROM shop_orders WHERE user_id=$1 AND payment_status IN ('paid','refunded') AND (
	 $4='all' OR ($4='processing' AND status IN ('processing','ready_for_pickup','shipped','payment_review'))
	 OR ($4='canceled' AND status IN ('canceled','cancel_pending')) OR ($4 NOT IN ('all','processing','canceled') AND status=$4))
	 ORDER BY created_at DESC,id LIMIT $2 OFFSET $3`
	return list[shop.Order](ctx, s, query, user, limit, offset, status)
}
