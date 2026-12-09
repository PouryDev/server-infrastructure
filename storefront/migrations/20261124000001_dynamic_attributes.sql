-- +goose Up
SELECT id FROM shop_catalog_state WHERE id=true FOR UPDATE;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION shop_catalog_refresh_product(target text) RETURNS void LANGUAGE plpgsql AS $$
DECLARE p shop_products; variants jsonb;
BEGIN
 SELECT * INTO p FROM shop_products WHERE id=target;
 IF NOT FOUND THEN
  DELETE FROM shop_catalog_cards WHERE product_id=target;
  RETURN;
 END IF;
 -- Only variant IDs still present in the product JSON are sellable. Removed
 -- historical variants can remain in shop_variants for order references.
 SELECT COALESCE(jsonb_agg(jsonb_build_object(
   'attributes',COALESCE(j->'attributes','{}'::jsonb),'id',v.id,'name',COALESCE(j->>'name',''),'sku',COALESCE(j->>'sku',''),
   'size',COALESCE(j->>'size',''),'color',COALESCE(j->>'color',''),
   'colorName',COALESCE(j->>'colorName',''),'image',COALESCE(j->>'image',''),
   'price',v.price,'oldPrice',COALESCE((j->>'oldPrice')::bigint,0),'stock',v.stock
 ) ORDER BY ord),'[]'::jsonb) INTO variants
 FROM jsonb_array_elements(CASE WHEN jsonb_typeof(p.data->'variants')='array' THEN p.data->'variants' ELSE '[]'::jsonb END) WITH ORDINALITY AS jv(j,ord)
 JOIN shop_variants v ON v.id=j->>'id' AND v.product_id=p.id;
 INSERT INTO shop_catalog_cards(product_id,slug,category,brand,tags,sizes,colors,category_path,search_text,active,available,price,discount,created_at,data)
 SELECT p.id,p.slug,shop_catalog_normalize(p.data->>'category'),shop_catalog_normalize(p.data->>'brand'),shop_catalog_labels(p.data->'tags'),
 COALESCE((SELECT array_agg(DISTINCT shop_catalog_normalize(v->>'size')) FILTER(WHERE COALESCE(v->>'size','')<>'') FROM jsonb_array_elements(variants) v),'{}'::text[]),
 COALESCE((SELECT array_agg(DISTINCT label ORDER BY label) FROM jsonb_array_elements(variants) v
 CROSS JOIN LATERAL (VALUES(shop_catalog_normalize(v->>'color')),(shop_catalog_normalize(v->>'colorName'))) colors(label)
 WHERE label<>''),'{}'::text[]),
 shop_catalog_labels(p.data->'categoryPath'),
 shop_catalog_normalize(concat_ws(' ',p.data->>'name',p.data->>'brand',p.data->>'category',array_to_string(shop_catalog_labels(p.data->'tags'),' '))),
 COALESCE((p.data->>'active')::boolean,false),
 EXISTS(SELECT 1 FROM jsonb_array_elements(variants) v WHERE (v->>'stock')::integer>0),
 COALESCE((SELECT min((v->>'price')::bigint) FROM jsonb_array_elements(variants) v WHERE (v->>'stock')::integer>0),(SELECT min((v->>'price')::bigint) FROM jsonb_array_elements(variants) v),0),
 COALESCE((SELECT max(CASE WHEN (v->>'oldPrice')::bigint>(v->>'price')::bigint THEN (((v->>'oldPrice')::bigint-(v->>'price')::bigint)*100/(v->>'oldPrice')::bigint)::integer ELSE 0 END) FROM jsonb_array_elements(variants) v),0),
 p.created_at,jsonb_build_object('id',p.id,'slug',p.slug,'name',COALESCE(p.data->>'name',''),'category',COALESCE(p.data->>'category',''),
 'tags',to_jsonb(shop_catalog_labels(p.data->'tags')),'brand',COALESCE(p.data->>'brand',''),'image',COALESCE(p.data->>'image',''),
 'images',COALESCE(p.data->'images','[]'::jsonb),'badge',COALESCE(p.data->>'badge',''),'active',COALESCE((p.data->>'active')::boolean,false),
 'categoryPath',COALESCE(p.data->'categoryPath','[]'::jsonb),'attributes',COALESCE(p.data->'attributes','[]'::jsonb),'createdAt',p.created_at,'updatedAt',p.updated_at,'variants',variants)
 ON CONFLICT(product_id) DO UPDATE SET slug=excluded.slug,category=excluded.category,brand=excluded.brand,tags=excluded.tags,sizes=excluded.sizes,colors=excluded.colors,category_path=excluded.category_path,
 search_text=excluded.search_text,active=excluded.active,available=excluded.available,price=excluded.price,discount=excluded.discount,created_at=excluded.created_at,data=excluded.data;
 WITH removed AS (
  DELETE FROM shop_collection_members m USING shop_catalog_collections c,shop_catalog_cards card
  WHERE m.collection_id=c.id AND m.product_id=target AND card.product_id=target AND NOT shop_catalog_matches(c,card)
  RETURNING m.collection_id
 ) UPDATE shop_catalog_collections c SET product_count=product_count-1 FROM removed WHERE c.id=removed.collection_id;
 WITH added AS (
  INSERT INTO shop_collection_members(collection_id,product_id,position)
  SELECT c.id,card.product_id,CASE WHEN c.mode='manual' THEN array_position(c.product_ids,card.product_id) ELSE 0 END
  FROM shop_catalog_collections c CROSS JOIN shop_catalog_cards card
  WHERE card.product_id=target AND shop_catalog_matches(c,card)
  ON CONFLICT(collection_id,product_id) DO NOTHING RETURNING collection_id
 ) UPDATE shop_catalog_collections c SET product_count=product_count+1 FROM added WHERE c.id=added.collection_id;
END;
$$;
-- +goose StatementEnd
SELECT shop_catalog_refresh_product(id) FROM shop_products;
SELECT shop_catalog_touch();

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION shop_catalog_refresh_product(target text) RETURNS void LANGUAGE plpgsql AS $$
DECLARE p shop_products; variants jsonb;
BEGIN
 SELECT * INTO p FROM shop_products WHERE id=target;
 IF NOT FOUND THEN
  DELETE FROM shop_catalog_cards WHERE product_id=target;
  RETURN;
 END IF;
 -- Only variant IDs still present in the product JSON are sellable. Removed
 -- historical variants can remain in shop_variants for order references.
 SELECT COALESCE(jsonb_agg(jsonb_build_object(
   'id',v.id,'name',COALESCE(j->>'name',''),'sku',COALESCE(j->>'sku',''),
   'size',COALESCE(j->>'size',''),'color',COALESCE(j->>'color',''),
   'colorName',COALESCE(j->>'colorName',''),'image',COALESCE(j->>'image',''),
   'price',v.price,'oldPrice',COALESCE((j->>'oldPrice')::bigint,0),'stock',v.stock
 ) ORDER BY ord),'[]'::jsonb) INTO variants
 FROM jsonb_array_elements(CASE WHEN jsonb_typeof(p.data->'variants')='array' THEN p.data->'variants' ELSE '[]'::jsonb END) WITH ORDINALITY AS jv(j,ord)
 JOIN shop_variants v ON v.id=j->>'id' AND v.product_id=p.id;
 INSERT INTO shop_catalog_cards(product_id,slug,category,brand,tags,sizes,colors,category_path,search_text,active,available,price,discount,created_at,data)
 SELECT p.id,p.slug,shop_catalog_normalize(p.data->>'category'),shop_catalog_normalize(p.data->>'brand'),shop_catalog_labels(p.data->'tags'),
 COALESCE((SELECT array_agg(DISTINCT shop_catalog_normalize(v->>'size')) FILTER(WHERE COALESCE(v->>'size','')<>'') FROM jsonb_array_elements(variants) v),'{}'::text[]),
 COALESCE((SELECT array_agg(DISTINCT label ORDER BY label) FROM jsonb_array_elements(variants) v
 CROSS JOIN LATERAL (VALUES(shop_catalog_normalize(v->>'color')),(shop_catalog_normalize(v->>'colorName'))) colors(label)
 WHERE label<>''),'{}'::text[]),
 shop_catalog_labels(p.data->'categoryPath'),
 shop_catalog_normalize(concat_ws(' ',p.data->>'name',p.data->>'brand',p.data->>'category',array_to_string(shop_catalog_labels(p.data->'tags'),' '))),
 COALESCE((p.data->>'active')::boolean,false),
 EXISTS(SELECT 1 FROM jsonb_array_elements(variants) v WHERE (v->>'stock')::integer>0),
 COALESCE((SELECT min((v->>'price')::bigint) FROM jsonb_array_elements(variants) v WHERE (v->>'stock')::integer>0),(SELECT min((v->>'price')::bigint) FROM jsonb_array_elements(variants) v),0),
 COALESCE((SELECT max(CASE WHEN (v->>'oldPrice')::bigint>(v->>'price')::bigint THEN (((v->>'oldPrice')::bigint-(v->>'price')::bigint)*100/(v->>'oldPrice')::bigint)::integer ELSE 0 END) FROM jsonb_array_elements(variants) v),0),
 p.created_at,jsonb_build_object('id',p.id,'slug',p.slug,'name',COALESCE(p.data->>'name',''),'category',COALESCE(p.data->>'category',''),
 'tags',to_jsonb(shop_catalog_labels(p.data->'tags')),'brand',COALESCE(p.data->>'brand',''),'image',COALESCE(p.data->>'image',''),
 'images',COALESCE(p.data->'images','[]'::jsonb),'badge',COALESCE(p.data->>'badge',''),'active',COALESCE((p.data->>'active')::boolean,false),
 'categoryPath',COALESCE(p.data->'categoryPath','[]'::jsonb),'createdAt',p.created_at,'updatedAt',p.updated_at,'variants',variants)
 ON CONFLICT(product_id) DO UPDATE SET slug=excluded.slug,category=excluded.category,brand=excluded.brand,tags=excluded.tags,sizes=excluded.sizes,colors=excluded.colors,category_path=excluded.category_path,
 search_text=excluded.search_text,active=excluded.active,available=excluded.available,price=excluded.price,discount=excluded.discount,created_at=excluded.created_at,data=excluded.data;
 WITH removed AS (
  DELETE FROM shop_collection_members m USING shop_catalog_collections c,shop_catalog_cards card
  WHERE m.collection_id=c.id AND m.product_id=target AND card.product_id=target AND NOT shop_catalog_matches(c,card)
  RETURNING m.collection_id
 ) UPDATE shop_catalog_collections c SET product_count=product_count-1 FROM removed WHERE c.id=removed.collection_id;
 WITH added AS (
  INSERT INTO shop_collection_members(collection_id,product_id,position)
  SELECT c.id,card.product_id,CASE WHEN c.mode='manual' THEN array_position(c.product_ids,card.product_id) ELSE 0 END
  FROM shop_catalog_collections c CROSS JOIN shop_catalog_cards card
  WHERE card.product_id=target AND shop_catalog_matches(c,card)
  ON CONFLICT(collection_id,product_id) DO NOTHING RETURNING collection_id
 ) UPDATE shop_catalog_collections c SET product_count=product_count+1 FROM added WHERE c.id=added.collection_id;
END;
$$;
-- +goose StatementEnd
SELECT shop_catalog_refresh_product(id) FROM shop_products;
SELECT shop_catalog_touch();
