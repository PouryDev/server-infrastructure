package store

import (
	"context"
	"encoding/json"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

// SeedDemoActivity inserts explicitly timestamped fixture events. Public event
// ingestion uses Event instead and always timestamps traffic on the server.
func (s *Store) SeedDemoActivity(ctx context.Context, events []shop.Event) error {
	if len(events) > 5000 {
		return shop.ErrInvalid
	}
	raw, err := json.Marshal(events)
	if err != nil {
		return err
	}
	_, err = s.DB.Querier(ctx).Exec(ctx, `INSERT INTO shop_events(kind,product_id,session,source,campaign,created_at)
	 SELECT e->>'kind',e->>'productId',e->>'session',e->>'source',e->>'campaign',(e->>'at')::timestamptz
	 FROM jsonb_array_elements($1::jsonb) e`, raw)
	return err
}
