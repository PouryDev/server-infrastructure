-- +goose Up
ALTER FUNCTION shop_catalog_public_config(jsonb) RENAME TO shop_catalog_public_config_v3;
-- +goose StatementBegin
CREATE FUNCTION shop_catalog_public_config(value jsonb) RETURNS jsonb LANGUAGE sql STABLE AS $$
 SELECT CASE WHEN value#>>'{theme,template}'='lenz-studio'
   THEN jsonb_set(shop_catalog_public_config_v3(value),'{theme,template}','"lenz-studio"')
   ELSE shop_catalog_public_config_v3(value) END
$$;
-- +goose StatementEnd
CREATE TABLE shop_tryon_settings (
    id boolean PRIMARY KEY DEFAULT true CHECK (id),
    model text NOT NULL,
    live_photo boolean NOT NULL DEFAULT false
);
CREATE TABLE shop_tryon_paid_attempt (
    id boolean PRIMARY KEY DEFAULT true CHECK (id),
    model text NOT NULL,
    cost_usd numeric(18,9),
    cost_kind text NOT NULL DEFAULT 'unknown' CHECK(cost_kind IN ('unknown','estimated','reported')),
    state text NOT NULL DEFAULT 'pending' CHECK(state IN ('pending','completed','failed')),
    provider_request_id text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE shop_tryon_paid_attempt,shop_tryon_settings;
DROP FUNCTION shop_catalog_public_config(jsonb);
ALTER FUNCTION shop_catalog_public_config_v3(jsonb) RENAME TO shop_catalog_public_config;
UPDATE shop_catalog_state SET config=shop_catalog_public_config((SELECT data FROM shop_settings WHERE id=true)) WHERE id=true;
SELECT shop_catalog_touch();
