-- +goose Up
-- Preserve Ulduz alongside Jemeh in the public configuration projection.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION shop_catalog_public_config(value jsonb) RETURNS jsonb LANGUAGE sql STABLE AS $$
 SELECT shop_catalog_public_config_base(value) || jsonb_build_object(
  'theme',shop_catalog_public_config_base(value)->'theme' || jsonb_build_object('template',CASE WHEN value#>>'{theme,template}' IN ('jemeh-shop','ulduz-gallery') THEN value#>>'{theme,template}' ELSE '' END,'darkLogo',COALESCE((value#>>'{theme,darkLogo}')::boolean,false),'mode',CASE WHEN value#>>'{theme,mode}'='dark' THEN 'dark' ELSE 'light' END),
  'returnPolicy',COALESCE(value->'returnPolicy','{}'::jsonb),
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
-- +goose StatementEnd
UPDATE shop_catalog_state SET config=shop_catalog_public_config((SELECT data FROM shop_settings WHERE id=true)) WHERE id=true;
SELECT shop_catalog_touch();
-- +goose Down
-- Keep the chosen storefront in the public projection used by SSR and clients.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION shop_catalog_public_config(value jsonb) RETURNS jsonb LANGUAGE sql STABLE AS $$
 SELECT shop_catalog_public_config_base(value) || jsonb_build_object(
  'theme',shop_catalog_public_config_base(value)->'theme' || jsonb_build_object('template',CASE WHEN value#>>'{theme,template}'='jemeh-shop' THEN 'jemeh-shop' ELSE '' END,'darkLogo',COALESCE((value#>>'{theme,darkLogo}')::boolean,false),'mode',CASE WHEN value#>>'{theme,mode}'='dark' THEN 'dark' ELSE 'light' END),
  'returnPolicy',COALESCE(value->'returnPolicy','{}'::jsonb),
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
-- +goose StatementEnd
UPDATE shop_catalog_state SET config=shop_catalog_public_config((SELECT data FROM shop_settings WHERE id=true)) WHERE id=true;
SELECT shop_catalog_touch();
