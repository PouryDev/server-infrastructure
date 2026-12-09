package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
)

func (s *Store) Wishlist(ctx context.Context, user string) ([]string, error) {
	var raw []byte
	err := s.DB.Querier(ctx).QueryRow(ctx, "SELECT product_ids FROM shop_wishlists WHERE user_id=$1", user).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	ids := []string{}
	if err = json.Unmarshal(raw, &ids); err != nil {
		return nil, err
	}
	if ids == nil {
		ids = []string{}
	}
	return ids, nil
}

func (s *Store) SaveWishlist(ctx context.Context, user string, ids []string) error {
	if ids == nil {
		ids = []string{}
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	_, err = s.DB.Querier(ctx).Exec(ctx, `INSERT INTO shop_wishlists(user_id,product_ids) VALUES($1,$2) ON CONFLICT(user_id) DO UPDATE SET product_ids=excluded.product_ids,updated_at=now()`, user, raw)
	return err
}

// ActiveProductIDs validates an entire selection in one query. It is independent
// of the public catalog page limit, so older favorites remain visible when a
// merchant's catalog grows beyond its first page.
func (s *Store) ActiveProductIDs(ctx context.Context, ids []string) ([]string, error) {
	if len(ids) == 0 {
		return []string{}, nil
	}
	rows, err := s.DB.Querier(ctx).Query(ctx, "SELECT id FROM shop_products WHERE id=ANY($1::text[]) AND data->>'active'='true'", ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
