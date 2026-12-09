-- +goose Up
ALTER FUNCTION shop_catalog_public_config(jsonb) RENAME TO shop_catalog_public_config_base;
-- +goose StatementBegin
CREATE FUNCTION shop_catalog_public_config(value jsonb) RETURNS jsonb LANGUAGE sql STABLE AS $$
 SELECT shop_catalog_public_config_base(value) || jsonb_build_object(
  'description',COALESCE(value->>'description',''),
  'announcement',COALESCE(value->>'announcement',''),
  'socialLinks',COALESCE(value->'socialLinks','[]'::jsonb),
  'contentPages',COALESCE(value->'contentPages','{}'::jsonb),
  'enamadHtml',COALESCE(value->>'enamadHtml',''),
  'promotions',COALESCE((SELECT jsonb_agg(jsonb_build_object(
    'id',id,'kind',data->>'kind','value',data->'value','cap',COALESCE(data->'cap','0'::jsonb),
    'products',COALESCE(data->'products','[]'::jsonb),'variants',COALESCE(data->'variants','[]'::jsonb),
    'categories',COALESCE(data->'categories','[]'::jsonb),'startsAt',data->>'startsAt','endsAt',data->>'endsAt'))
   FROM shop_campaigns WHERE data->>'active'='true' AND data->>'automatic'='true'
    AND data->>'kind' IN ('percent','fixed') AND COALESCE(data->>'stackable','false')='false'
    AND COALESCE(data->>'firstOrder','false')='false'
    AND COALESCE((data->>'minSubtotal')::bigint,0)=0 AND COALESCE((data->>'minQuantity')::int,0)<=1
    AND COALESCE((data->>'limit')::int,0)=0 AND COALESCE((data->>'perCustomer')::int,0)=0
    AND jsonb_array_length(COALESCE(NULLIF(data->'phones','null'::jsonb),'[]'::jsonb))=0
    AND jsonb_array_length(COALESCE(NULLIF(data->'tags','null'::jsonb),'[]'::jsonb))=0),'[]'::jsonb))
$$;
CREATE FUNCTION shop_catalog_campaign_changed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 UPDATE shop_catalog_state SET config=shop_catalog_public_config((SELECT data FROM shop_settings WHERE id=true)) WHERE id=true;
 PERFORM shop_catalog_touch();
 RETURN NULL;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER shop_catalog_campaign_lock BEFORE INSERT OR UPDATE OR DELETE ON shop_campaigns FOR EACH STATEMENT EXECUTE FUNCTION shop_catalog_lock_changed();
CREATE TRIGGER shop_catalog_campaign_change AFTER INSERT OR UPDATE OR DELETE ON shop_campaigns FOR EACH STATEMENT EXECUTE FUNCTION shop_catalog_campaign_changed();
UPDATE shop_catalog_state SET config=shop_catalog_public_config((SELECT data FROM shop_settings WHERE id=true)) WHERE id=true;
SELECT shop_catalog_touch();
-- +goose Down
DROP TRIGGER shop_catalog_campaign_change ON shop_campaigns;
DROP TRIGGER shop_catalog_campaign_lock ON shop_campaigns;
DROP FUNCTION shop_catalog_campaign_changed();
DROP FUNCTION shop_catalog_public_config(jsonb);
ALTER FUNCTION shop_catalog_public_config_base(jsonb) RENAME TO shop_catalog_public_config;
UPDATE shop_catalog_state SET config=shop_catalog_public_config((SELECT data FROM shop_settings WHERE id=true)) WHERE id=true;
SELECT shop_catalog_touch();
