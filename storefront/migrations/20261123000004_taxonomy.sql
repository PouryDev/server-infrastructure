-- +goose Up
CREATE TABLE shop_categories (
 id text PRIMARY KEY,
 name text NOT NULL CHECK(char_length(name)>0 AND octet_length(name)<=200 AND shop_catalog_normalize(name)<>'' AND name ~ '[[:alnum:]]'),
 normalized_name text GENERATED ALWAYS AS (shop_catalog_normalize(name)) STORED UNIQUE,
 slug text NOT NULL UNIQUE,
 parent_id text REFERENCES shop_categories(id),
 image text NOT NULL DEFAULT '',
 description text NOT NULL DEFAULT '',
 active boolean NOT NULL DEFAULT true,
 position integer NOT NULL DEFAULT 0,
 revision integer NOT NULL DEFAULT 1,
 CHECK(parent_id IS NULL OR parent_id<>id)
);
CREATE INDEX shop_categories_parent ON shop_categories(parent_id,position,id);
CREATE TABLE shop_brands (
 id text PRIMARY KEY,
 name text NOT NULL CHECK(char_length(name)>0 AND octet_length(name)<=200 AND shop_catalog_normalize(name)<>'' AND name ~ '[[:alnum:]]'),
 normalized_name text GENERATED ALWAYS AS (shop_catalog_normalize(name)) STORED UNIQUE,
 slug text NOT NULL UNIQUE,
 logo text NOT NULL DEFAULT '',
 description text NOT NULL DEFAULT '',
 active boolean NOT NULL DEFAULT true,
 position integer NOT NULL DEFAULT 0,
 revision integer NOT NULL DEFAULT 1
);
ALTER TABLE shop_products ADD COLUMN category_id text REFERENCES shop_categories(id);
ALTER TABLE shop_products ADD COLUMN brand_id text REFERENCES shop_brands(id);
CREATE INDEX shop_products_category ON shop_products(category_id);
CREATE INDEX shop_products_brand ON shop_products(brand_id) WHERE brand_id IS NOT NULL;
ALTER TABLE shop_catalog_cards ADD COLUMN category_path text[] NOT NULL DEFAULT '{}';
CREATE INDEX shop_catalog_cards_category_path ON shop_catalog_cards USING gin(category_path) WHERE active;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION shop_catalog_matches(c shop_catalog_collections,p shop_catalog_cards) RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
 SELECT p.active AND CASE WHEN c.mode='manual' THEN p.product_id=ANY(c.product_ids)
 ELSE p.available AND cardinality(c.categories)+cardinality(c.tags)>0 AND
 CASE WHEN c.match='any' THEN (p.category=ANY(c.categories) OR c.categories && p.category_path) OR p.tags && c.tags
 ELSE (cardinality(c.categories)=0 OR p.category=ANY(c.categories) OR c.categories && p.category_path) AND p.tags @> c.tags END END
$$;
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
CREATE FUNCTION shop_taxonomy_product_labels() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE category_key text; brand_key text; category_name text=''; brand_name text=''; label text; category_path jsonb='[]'::jsonb;
BEGIN
 IF COALESCE(NEW.data->>'categoryId','')<>'' THEN
  SELECT id,name INTO category_key,category_name FROM shop_categories WHERE id=NEW.data->>'categoryId';
  IF NOT FOUND THEN RAISE EXCEPTION 'Unknown category' USING ERRCODE='23503'; END IF;
 ELSIF shop_catalog_normalize(NEW.data->>'category')<>'' AND NEW.data->>'category' ~ '[[:alnum:]]' THEN
  label=btrim(NEW.data->>'category');
  INSERT INTO shop_categories(id,name,slug)
  VALUES('category-'||md5(shop_catalog_normalize(label)),label,'category-'||md5(shop_catalog_normalize(label)))
  ON CONFLICT(normalized_name) DO NOTHING;
  SELECT id,name INTO category_key,category_name FROM shop_categories WHERE normalized_name=shop_catalog_normalize(label);
 END IF;
 -- Explicit null wins over a stale display label. Legacy imports omit brandId
 -- and may still resolve a nonempty display label to a managed identity.
 IF NEW.data ? 'brandId' AND NEW.data->'brandId'='null'::jsonb THEN
  brand_key=NULL;
  brand_name='';
 ELSIF COALESCE(NEW.data->>'brandId','')<>'' THEN
  SELECT id,name INTO brand_key,brand_name FROM shop_brands WHERE id=NEW.data->>'brandId';
  IF NOT FOUND THEN RAISE EXCEPTION 'Unknown brand' USING ERRCODE='23503'; END IF;
 ELSIF shop_catalog_normalize(NEW.data->>'brand')<>'' AND NEW.data->>'brand' ~ '[[:alnum:]]' THEN
  label=btrim(NEW.data->>'brand');
  INSERT INTO shop_brands(id,name,slug)
  VALUES('brand-'||md5(shop_catalog_normalize(label)),label,'brand-'||md5(shop_catalog_normalize(label)))
  ON CONFLICT(normalized_name) DO NOTHING;
  SELECT id,name INTO brand_key,brand_name FROM shop_brands WHERE normalized_name=shop_catalog_normalize(label);
 END IF;
 IF category_key IS NOT NULL THEN
  WITH RECURSIVE parents AS (
   SELECT id,parent_id,name,1 depth FROM shop_categories WHERE id=category_key
   UNION ALL SELECT c.id,c.parent_id,c.name,p.depth+1 FROM shop_categories c JOIN parents p ON c.id=p.parent_id WHERE p.depth<16
  ) SELECT COALESCE(jsonb_agg(name ORDER BY depth DESC),'[]'::jsonb) INTO category_path FROM parents;
 END IF;
 NEW.category_id=category_key;
 NEW.brand_id=brand_key;
 NEW.data=NEW.data||jsonb_build_object('categoryId',category_key,'category',COALESCE(category_name,''),'categoryPath',category_path,'brandId',brand_key,'brand',COALESCE(brand_name,''));
 RETURN NEW;
END;
$$;
CREATE FUNCTION shop_taxonomy_category_parent() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.parent_id IS NOT NULL AND EXISTS(
  WITH RECURSIVE parents AS (
   SELECT id,parent_id FROM shop_categories WHERE id=NEW.parent_id
   UNION SELECT c.id,c.parent_id FROM shop_categories c JOIN parents p ON c.id=p.parent_id
  ) SELECT 1 FROM parents WHERE id=NEW.id
 ) THEN RAISE EXCEPTION 'Category parent cycle' USING ERRCODE='23514'; END IF;
 IF (WITH RECURSIVE parents AS (
  SELECT id,parent_id FROM shop_categories WHERE id=NEW.parent_id
  UNION ALL SELECT c.id,c.parent_id FROM shop_categories c JOIN parents p ON c.id=p.parent_id
 ) SELECT count(*) FROM parents)+(WITH RECURSIVE children AS (
  SELECT NEW.id id,1 depth UNION ALL SELECT c.id,p.depth+1 FROM shop_categories c JOIN children p ON c.parent_id=p.id
 ) SELECT max(depth) FROM children)>16 THEN
  RAISE EXCEPTION 'Category hierarchy exceeds 16 levels' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END;
$$;
CREATE FUNCTION shop_taxonomy_category_changed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='UPDATE' AND (OLD.name,OLD.parent_id) IS DISTINCT FROM (NEW.name,NEW.parent_id) THEN
  WITH RECURSIVE children AS (SELECT NEW.id id UNION ALL SELECT c.id FROM shop_categories c JOIN children p ON c.parent_id=p.id)
  UPDATE shop_products SET data=data,updated_at=now() WHERE category_id IN(SELECT id FROM children);
 END IF;
 IF TG_OP='UPDATE' AND OLD.name IS DISTINCT FROM NEW.name THEN
  -- The public collection contract accepts normalized category labels. Rename
  -- their stored rule references atomically with the managed category identity.
  UPDATE shop_settings SET revision=revision+1,
   data=jsonb_set(jsonb_set(data,'{revision}',to_jsonb(revision+1)),'{collections}',
    COALESCE((SELECT jsonb_agg(CASE WHEN COALESCE(c#>'{rule,categories}','[]'::jsonb) ? shop_catalog_normalize(OLD.name)
     OR EXISTS(SELECT 1 FROM jsonb_array_elements_text(COALESCE(c#>'{rule,categories}','[]'::jsonb)) AS labels(value) WHERE shop_catalog_normalize(labels.value)=shop_catalog_normalize(OLD.name))
     THEN jsonb_set(c,'{rule,categories}',COALESCE((SELECT jsonb_agg(CASE WHEN shop_catalog_normalize(labels.value)=shop_catalog_normalize(OLD.name) THEN shop_catalog_normalize(NEW.name) ELSE labels.value END)
      FROM jsonb_array_elements_text(COALESCE(c#>'{rule,categories}','[]'::jsonb)) AS labels(value)),'[]'::jsonb)) ELSE c END)
     FROM jsonb_array_elements(COALESCE(data->'collections','[]'::jsonb)) c),'[]'::jsonb))
   WHERE EXISTS(SELECT 1 FROM jsonb_array_elements(COALESCE(data->'collections','[]'::jsonb)) c,
    jsonb_array_elements_text(COALESCE(c#>'{rule,categories}','[]'::jsonb)) AS labels(value) WHERE shop_catalog_normalize(labels.value)=shop_catalog_normalize(OLD.name));
 END IF;
 PERFORM shop_catalog_touch();
 RETURN COALESCE(NEW,OLD);
END;
$$;
CREATE FUNCTION shop_taxonomy_brand_changed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='UPDATE' AND OLD.name IS DISTINCT FROM NEW.name THEN
  UPDATE shop_products SET data=jsonb_set(data,'{brand}',to_jsonb(NEW.name)),updated_at=now() WHERE brand_id=NEW.id;
 END IF;
 PERFORM shop_catalog_touch();
 RETURN COALESCE(NEW,OLD);
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER shop_categories_lock BEFORE INSERT OR UPDATE OR DELETE ON shop_categories FOR EACH STATEMENT EXECUTE FUNCTION shop_catalog_lock_changed();
CREATE TRIGGER shop_brands_lock BEFORE INSERT OR UPDATE OR DELETE ON shop_brands FOR EACH STATEMENT EXECUTE FUNCTION shop_catalog_lock_changed();
CREATE TRIGGER shop_categories_parent BEFORE INSERT OR UPDATE OF parent_id ON shop_categories FOR EACH ROW EXECUTE FUNCTION shop_taxonomy_category_parent();
CREATE TRIGGER shop_categories_change AFTER INSERT OR UPDATE OR DELETE ON shop_categories FOR EACH ROW EXECUTE FUNCTION shop_taxonomy_category_changed();
CREATE TRIGGER shop_brands_change AFTER INSERT OR UPDATE OR DELETE ON shop_brands FOR EACH ROW EXECUTE FUNCTION shop_taxonomy_brand_changed();
CREATE TRIGGER shop_products_taxonomy BEFORE INSERT OR UPDATE OF data ON shop_products FOR EACH ROW EXECUTE FUNCTION shop_taxonomy_product_labels();

-- Backfill labels without altering product prices, stock or publication state.
INSERT INTO shop_categories(id,name,slug)
 SELECT 'category-'||md5(label),min(name),'category-'||md5(label) FROM (
  SELECT shop_catalog_normalize(data->>'category') label,btrim(data->>'category') name FROM shop_products
 ) labels WHERE label<>'' AND name ~ '[[:alnum:]]' GROUP BY label ON CONFLICT(normalized_name) DO NOTHING;
INSERT INTO shop_brands(id,name,slug)
 SELECT 'brand-'||md5(label),min(name),'brand-'||md5(label) FROM (
  SELECT shop_catalog_normalize(data->>'brand') label,btrim(data->>'brand') name FROM shop_products
 ) labels WHERE label<>'' AND name ~ '[[:alnum:]]' GROUP BY label ON CONFLICT(normalized_name) DO NOTHING;
UPDATE shop_products SET data=data;
SELECT shop_catalog_touch();

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION shop_catalog_matches(c shop_catalog_collections,p shop_catalog_cards) RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
 SELECT p.active AND CASE WHEN c.mode='manual' THEN p.product_id=ANY(c.product_ids)
 ELSE p.available AND cardinality(c.categories)+cardinality(c.tags)>0 AND
 CASE WHEN c.match='any' THEN p.category=ANY(c.categories) OR p.tags && c.tags
 ELSE (cardinality(c.categories)=0 OR p.category=ANY(c.categories)) AND p.tags @> c.tags END END
$$;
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
 INSERT INTO shop_catalog_cards(product_id,slug,category,brand,tags,sizes,colors,search_text,active,available,price,discount,created_at,data)
 SELECT p.id,p.slug,shop_catalog_normalize(p.data->>'category'),shop_catalog_normalize(p.data->>'brand'),shop_catalog_labels(p.data->'tags'),
 COALESCE((SELECT array_agg(DISTINCT shop_catalog_normalize(v->>'size')) FILTER(WHERE COALESCE(v->>'size','')<>'') FROM jsonb_array_elements(variants) v),'{}'::text[]),
 COALESCE((SELECT array_agg(DISTINCT label ORDER BY label) FROM jsonb_array_elements(variants) v
 CROSS JOIN LATERAL (VALUES(shop_catalog_normalize(v->>'color')),(shop_catalog_normalize(v->>'colorName'))) colors(label)
 WHERE label<>''),'{}'::text[]),
 shop_catalog_normalize(concat_ws(' ',p.data->>'name',p.data->>'brand',p.data->>'category',array_to_string(shop_catalog_labels(p.data->'tags'),' '))),
 COALESCE((p.data->>'active')::boolean,false),
 EXISTS(SELECT 1 FROM jsonb_array_elements(variants) v WHERE (v->>'stock')::integer>0),
 COALESCE((SELECT min((v->>'price')::bigint) FROM jsonb_array_elements(variants) v WHERE (v->>'stock')::integer>0),(SELECT min((v->>'price')::bigint) FROM jsonb_array_elements(variants) v),0),
 COALESCE((SELECT max(CASE WHEN (v->>'oldPrice')::bigint>(v->>'price')::bigint THEN (((v->>'oldPrice')::bigint-(v->>'price')::bigint)*100/(v->>'oldPrice')::bigint)::integer ELSE 0 END) FROM jsonb_array_elements(variants) v),0),
 p.created_at,jsonb_build_object('id',p.id,'slug',p.slug,'name',COALESCE(p.data->>'name',''),'category',COALESCE(p.data->>'category',''),
 'tags',to_jsonb(shop_catalog_labels(p.data->'tags')),'brand',COALESCE(p.data->>'brand',''),'image',COALESCE(p.data->>'image',''),
 'images',COALESCE(p.data->'images','[]'::jsonb),'badge',COALESCE(p.data->>'badge',''),'active',COALESCE((p.data->>'active')::boolean,false),
 'createdAt',p.created_at,'updatedAt',p.updated_at,'variants',variants)
 ON CONFLICT(product_id) DO UPDATE SET slug=excluded.slug,category=excluded.category,brand=excluded.brand,tags=excluded.tags,sizes=excluded.sizes,colors=excluded.colors,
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
DROP TRIGGER shop_products_taxonomy ON shop_products;
DROP TRIGGER shop_brands_change ON shop_brands;
DROP TRIGGER shop_categories_change ON shop_categories;
DROP TRIGGER shop_categories_parent ON shop_categories;
DROP TRIGGER shop_brands_lock ON shop_brands;
DROP TRIGGER shop_categories_lock ON shop_categories;
ALTER TABLE shop_products DROP COLUMN brand_id,DROP COLUMN category_id;
ALTER TABLE shop_catalog_cards DROP COLUMN category_path;
DROP TABLE shop_brands,shop_categories;
DROP FUNCTION shop_taxonomy_brand_changed(),shop_taxonomy_category_changed(),shop_taxonomy_category_parent(),shop_taxonomy_product_labels();
