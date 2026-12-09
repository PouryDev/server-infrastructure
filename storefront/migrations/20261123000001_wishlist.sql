-- +goose Up
CREATE TABLE shop_wishlists (
 user_id text PRIMARY KEY REFERENCES shop_users(id) ON DELETE CASCADE,
 product_ids jsonb NOT NULL DEFAULT '[]'::jsonb,
 updated_at timestamptz NOT NULL DEFAULT now(),
 CHECK (jsonb_typeof(product_ids) = 'array' AND jsonb_array_length(product_ids) <= 500)
);

-- +goose Down
DROP TABLE shop_wishlists;
