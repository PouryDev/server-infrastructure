-- +goose Up
ALTER FUNCTION shop_catalog_public_config(jsonb) RENAME TO shop_catalog_public_config_v2;
-- +goose StatementBegin
CREATE FUNCTION shop_catalog_public_config(value jsonb) RETURNS jsonb LANGUAGE sql STABLE AS $$
 SELECT jsonb_set(shop_catalog_public_config_v2(value),'{theme,template}',
   to_jsonb(CASE WHEN value#>>'{theme,template}' IN ('jemeh-shop','ulduz-gallery','hamid-diamond')
     THEN value#>>'{theme,template}' ELSE '' END))
$$;
-- +goose StatementEnd
UPDATE shop_catalog_state SET config=shop_catalog_public_config((SELECT data FROM shop_settings WHERE id=true)) WHERE id=true;
SELECT shop_catalog_touch();

-- +goose Down
DROP FUNCTION shop_catalog_public_config(jsonb);
ALTER FUNCTION shop_catalog_public_config_v2(jsonb) RENAME TO shop_catalog_public_config;
UPDATE shop_catalog_state SET config=shop_catalog_public_config((SELECT data FROM shop_settings WHERE id=true)) WHERE id=true;
SELECT shop_catalog_touch();
