package store

import "context"

// CatalogRanking exposes only product IDs. Quantities and revenue stay private.
func (s *Store) CatalogRanking(ctx context.Context) ([]string, error) {
	rows, err := s.DB.Querier(ctx).Query(ctx, `
		SELECT line->>'productId' AS product_id
		FROM shop_orders o
		CROSS JOIN LATERAL jsonb_array_elements(o.data#>'{quote,lines}') AS line
		JOIN shop_products p ON p.id=line->>'productId'
		WHERE o.payment_status='paid'
		  AND o.status NOT IN ('canceled','cancel_pending')
		  AND o.created_at >= now()-interval '90 days'
		  AND p.data @> '{"active":true}'::jsonb
		GROUP BY line->>'productId'
		ORDER BY sum((line->>'quantity')::bigint) DESC, line->>'productId'
		LIMIT 500`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
