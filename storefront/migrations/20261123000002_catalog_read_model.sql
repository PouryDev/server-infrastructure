-- +goose Up
-- PostgreSQL owns the durable catalog projection. Redis only caches these public
-- rows; stock, rules and their visible membership commit together.
CREATE TABLE shop_catalog_state (
 id boolean PRIMARY KEY DEFAULT true CHECK(id),
 revision bigint NOT NULL DEFAULT 1,
 config jsonb NOT NULL DEFAULT '{}'::jsonb
);
INSERT INTO shop_catalog_state(id) VALUES(true);
CREATE TABLE shop_catalog_outbox (
 id boolean PRIMARY KEY DEFAULT true CHECK(id),
 generation bigint NOT NULL,
 lease text NOT NULL DEFAULT '',
 leased_until timestamptz NOT NULL DEFAULT '-infinity',
 available_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE shop_catalog_cards (
 product_id text PRIMARY KEY REFERENCES shop_products(id) ON DELETE CASCADE,
 slug text NOT NULL UNIQUE,
 category text NOT NULL DEFAULT '',
 brand text NOT NULL DEFAULT '',
 tags text[] NOT NULL DEFAULT '{}',
 sizes text[] NOT NULL DEFAULT '{}',
 colors text[] NOT NULL DEFAULT '{}',
 search_text text NOT NULL DEFAULT '',
 active boolean NOT NULL,
 available boolean NOT NULL,
 price bigint NOT NULL DEFAULT 0,
 discount integer NOT NULL DEFAULT 0,
 popularity bigint NOT NULL DEFAULT 0,
 created_at timestamptz NOT NULL,
 data jsonb NOT NULL
);
CREATE INDEX shop_catalog_cards_newest ON shop_catalog_cards(created_at DESC,product_id) WHERE active;
CREATE INDEX shop_catalog_cards_available ON shop_catalog_cards(created_at DESC,product_id) WHERE active AND available;
CREATE INDEX shop_catalog_cards_popular ON shop_catalog_cards(popularity DESC,created_at DESC,product_id) WHERE active;
CREATE INDEX shop_catalog_cards_discount ON shop_catalog_cards(discount DESC,created_at DESC,product_id) WHERE active AND discount>0;
CREATE INDEX shop_catalog_cards_price ON shop_catalog_cards(price,product_id) WHERE active;
CREATE INDEX shop_catalog_cards_category ON shop_catalog_cards(category,created_at DESC,product_id) WHERE active;
CREATE INDEX shop_catalog_cards_brand ON shop_catalog_cards(brand,product_id) WHERE active;
CREATE INDEX shop_catalog_cards_tags ON shop_catalog_cards USING gin(tags) WHERE active;
CREATE INDEX shop_catalog_cards_sizes ON shop_catalog_cards USING gin(sizes) WHERE active;
CREATE INDEX shop_catalog_cards_colors ON shop_catalog_cards USING gin(colors) WHERE active;
CREATE INDEX shop_catalog_cards_search ON shop_catalog_cards USING gin(to_tsvector('simple',search_text)) WHERE active;
CREATE TABLE shop_catalog_sales_daily (
 product_id text NOT NULL REFERENCES shop_products(id) ON DELETE CASCADE,
 sold_on date NOT NULL,
 quantity bigint NOT NULL,
 PRIMARY KEY(product_id,sold_on)
);
CREATE INDEX shop_catalog_sales_daily_expiry ON shop_catalog_sales_daily(sold_on,product_id);
CREATE TABLE shop_catalog_collections (
 id text PRIMARY KEY,
 slug text NOT NULL UNIQUE,
 position integer NOT NULL DEFAULT 0,
 active boolean NOT NULL,
 mode text NOT NULL CHECK(mode IN ('manual','automatic')),
 match text NOT NULL CHECK(match IN ('all','any')),
 categories text[] NOT NULL DEFAULT '{}',
 tags text[] NOT NULL DEFAULT '{}',
 product_ids text[] NOT NULL DEFAULT '{}',
 product_count integer NOT NULL DEFAULT 0,
 data jsonb NOT NULL
);
CREATE TABLE shop_collection_members (
 collection_id text NOT NULL REFERENCES shop_catalog_collections(id) ON DELETE CASCADE,
 product_id text NOT NULL REFERENCES shop_catalog_cards(product_id) ON DELETE CASCADE,
 position integer NOT NULL DEFAULT 0,
 PRIMARY KEY(collection_id,product_id)
);
CREATE INDEX shop_collection_members_page ON shop_collection_members(collection_id,position,product_id);
CREATE INDEX shop_collection_members_product ON shop_collection_members(product_id,collection_id);

-- +goose StatementBegin
CREATE FUNCTION shop_catalog_normalize(value text) RETURNS text LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
 SELECT lower(btrim(regexp_replace(translate(COALESCE(value,''),'يىك‌','ییک '),'[[:space:]]+',' ','g')))
$$;
CREATE FUNCTION shop_catalog_labels(value jsonb) RETURNS text[] LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
 SELECT COALESCE(array_agg(label ORDER BY label),'{}'::text[]) FROM (
 SELECT DISTINCT shop_catalog_normalize(v) label
 FROM jsonb_array_elements_text(CASE WHEN jsonb_typeof(value)='array' THEN value ELSE '[]'::jsonb END) v
 WHERE shop_catalog_normalize(v)<>''
 ) labels
$$;
CREATE FUNCTION shop_catalog_lock_changed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 -- Lock before source row locks, including the legacy variant -> product sync
 -- trigger. Reserve(variant) and SaveProduct(product -> variants) cannot invert
 -- their lock order. Store.Atomic also acquires this before explicit row reads.
 PERFORM 1 FROM shop_catalog_state WHERE id=true FOR UPDATE;
 RETURN NULL;
END;
$$;
CREATE FUNCTION shop_catalog_touch() RETURNS void LANGUAGE plpgsql AS $$
DECLARE version bigint;
BEGIN
 UPDATE shop_catalog_state SET revision=revision+1 WHERE id=true RETURNING revision INTO version;
 INSERT INTO shop_catalog_outbox(id,generation) VALUES(true,version)
 ON CONFLICT(id) DO UPDATE SET generation=excluded.generation,available_at=clock_timestamp();
END;
$$;
CREATE FUNCTION shop_catalog_matches(c shop_catalog_collections,p shop_catalog_cards) RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
 SELECT p.active AND CASE WHEN c.mode='manual' THEN p.product_id=ANY(c.product_ids)
 ELSE p.available AND cardinality(c.categories)+cardinality(c.tags)>0 AND
 CASE WHEN c.match='any' THEN p.category=ANY(c.categories) OR p.tags && c.tags
 ELSE (cardinality(c.categories)=0 OR p.category=ANY(c.categories)) AND p.tags @> c.tags END END
$$;
CREATE FUNCTION shop_catalog_refresh_product(target text) RETURNS void LANGUAGE plpgsql AS $$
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
 COALESCE((SELECT array_agg(DISTINCT shop_catalog_normalize(v->>'color')) FILTER(WHERE COALESCE(v->>'color','')<>'') FROM jsonb_array_elements(variants) v),'{}'::text[]),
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
CREATE FUNCTION shop_catalog_public_config(value jsonb) RETURNS jsonb LANGUAGE sql IMMUTABLE AS $$
 SELECT jsonb_build_object(
 'revision',COALESCE(value->'revision','1'::jsonb),'name',COALESCE(value->'name','""'::jsonb),'logo',COALESCE(value->'logo','""'::jsonb),
 'theme',jsonb_build_object('primary',COALESCE(NULLIF(value#>>'{theme,primary}',''),'#00bf6f'),'accent',COALESCE(NULLIF(value#>>'{theme,accent}',''),'#ff5f55')),
 'modules',COALESCE(value->'modules','{}'::jsonb)-'blog',
 'banners',COALESCE((SELECT jsonb_agg(jsonb_build_object('id',b->>'id','image',b->>'image','mobileImage',COALESCE(b->>'mobileImage',''),'alt',b->>'alt','href',b->>'href','active',true)) FROM jsonb_array_elements(CASE WHEN jsonb_typeof(value->'banners')='array' THEN value->'banners' ELSE '[]'::jsonb END) b WHERE b->>'active'='true'),'[]'::jsonb),
 'gateways',COALESCE((SELECT jsonb_agg(jsonb_build_object('id',g->>'id','name',g->>'name','description',COALESCE(g->>'description',''),'enabled',true,'bnpl',COALESCE((g->>'bnpl')::boolean,false),'sandbox',COALESCE((g->>'sandbox')::boolean,false),'configured',true,'policy','{}'::jsonb)) FROM jsonb_array_elements(CASE WHEN jsonb_typeof(value->'gateways')='array' THEN value->'gateways' ELSE '[]'::jsonb END) g WHERE g->>'enabled'='true' AND COALESCE(g->>'credential','')<>''),'[]'::jsonb),
 'gapchiUrl',CASE WHEN value#>>'{modules,support}'='true' THEN COALESCE(value->>'gapchiUrl','') ELSE '' END,
 'gapchiChannel',CASE WHEN value#>>'{modules,support}'='true' THEN COALESCE(value->>'gapchiChannel','') ELSE '' END,
 'shipping',COALESCE(value->'shipping','0'::jsonb),'freeShipping',COALESCE(value->'freeShipping','0'::jsonb),
 'deliveryMethods',COALESCE(value->'deliveryMethods','[]'::jsonb))
$$;
CREATE FUNCTION shop_catalog_refresh_settings(value jsonb) RETURNS void LANGUAGE plpgsql AS $$
DECLARE item jsonb; previous shop_catalog_collections; current_rule shop_catalog_collections; ids text[]='{}'; normalized jsonb;
BEGIN
 UPDATE shop_catalog_state SET config=shop_catalog_public_config(value) WHERE id=true;
 FOR item IN SELECT c FROM jsonb_array_elements(CASE WHEN jsonb_typeof(value->'collections')='array' THEN value->'collections' ELSE '[]'::jsonb END) c LOOP
  ids=array_append(ids,item->>'id');
  SELECT * INTO previous FROM shop_catalog_collections WHERE id=item->>'id';
  normalized=jsonb_build_object('id',item->>'id','slug',COALESCE(NULLIF(item->>'slug',''),lower(replace(item->>'id','_','-'))),
   'name',COALESCE(item->>'name',''),'description',COALESCE(item->>'description',''),'image',COALESCE(item->>'image',''),
   'active',COALESCE((item->>'active')::boolean,(item->>'enabled')::boolean,false),'position',COALESCE((item->>'position')::integer,0),
   'mode',CASE WHEN item->>'mode'='automatic' AND cardinality(shop_catalog_labels(item#>'{rule,categories}'))+cardinality(shop_catalog_labels(item#>'{rule,tags}'))>0 THEN 'automatic' ELSE 'manual' END,
   'rule',jsonb_build_object('categories',to_jsonb(shop_catalog_labels(item#>'{rule,categories}')),'tags',to_jsonb(shop_catalog_labels(item#>'{rule,tags}')),'match',CASE WHEN item#>>'{rule,match}'='any' THEN 'any' ELSE 'all' END),
   'productIds',CASE WHEN jsonb_typeof(item->'productIds')='array' THEN item->'productIds' ELSE '[]'::jsonb END);
  INSERT INTO shop_catalog_collections(id,slug,position,active,mode,match,categories,tags,product_ids,data)
  VALUES(normalized->>'id',normalized->>'slug',(normalized->>'position')::integer,
    (normalized->>'active')::boolean AND COALESCE(value#>>'{modules,collections}'='true',false),normalized->>'mode',normalized#>>'{rule,match}',
    shop_catalog_labels(normalized#>'{rule,categories}'),shop_catalog_labels(normalized#>'{rule,tags}'),
    ARRAY(SELECT jsonb_array_elements_text(normalized->'productIds')),normalized)
  ON CONFLICT(id) DO UPDATE SET slug=excluded.slug,position=excluded.position,active=excluded.active,mode=excluded.mode,match=excluded.match,categories=excluded.categories,tags=excluded.tags,product_ids=excluded.product_ids,data=excluded.data
  RETURNING * INTO current_rule;
  -- Branding and credential changes never scan/rebuild the product catalog.
  IF previous.id IS NULL OR (previous.mode,previous.match,previous.categories,previous.tags,previous.product_ids) IS DISTINCT FROM (current_rule.mode,current_rule.match,current_rule.categories,current_rule.tags,current_rule.product_ids) THEN
   DELETE FROM shop_collection_members WHERE collection_id=current_rule.id;
   INSERT INTO shop_collection_members(collection_id,product_id,position)
   SELECT current_rule.id,card.product_id,CASE WHEN current_rule.mode='manual' THEN array_position(current_rule.product_ids,card.product_id) ELSE 0 END
   FROM shop_catalog_cards card WHERE shop_catalog_matches(current_rule,card);
   UPDATE shop_catalog_collections SET product_count=(SELECT count(*) FROM shop_collection_members WHERE collection_id=current_rule.id) WHERE id=current_rule.id;
  END IF;
 END LOOP;
 DELETE FROM shop_catalog_collections WHERE NOT(id=ANY(ids));
END;
$$;
CREATE FUNCTION shop_catalog_product_changed() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE target text;
BEGIN
 -- Serialize projection generation, membership and config changes. This is a
 -- transaction row lock, safe through PgBouncer, not a session advisory lock.
 PERFORM 1 FROM shop_catalog_state WHERE id=true FOR UPDATE;
 IF TG_OP='DELETE' THEN
  UPDATE shop_catalog_collections c SET product_count=product_count-1 WHERE EXISTS(SELECT 1 FROM shop_collection_members m WHERE m.collection_id=c.id AND m.product_id=OLD.id);
  PERFORM shop_catalog_touch();
  RETURN OLD;
 END IF;
 target=NEW.id;
 PERFORM shop_catalog_refresh_product(target);
 PERFORM shop_catalog_touch();
 RETURN NEW;
END;
$$;
CREATE FUNCTION shop_catalog_variant_changed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 PERFORM 1 FROM shop_catalog_state WHERE id=true FOR UPDATE;
 IF TG_OP='DELETE' THEN
  PERFORM shop_catalog_refresh_product(OLD.product_id);
  PERFORM shop_catalog_touch();
  RETURN OLD;
 END IF;
 IF TG_OP='UPDATE' AND OLD.product_id<>NEW.product_id THEN
  PERFORM shop_catalog_refresh_product(OLD.product_id);
 END IF;
 PERFORM shop_catalog_refresh_product(NEW.product_id);
 PERFORM shop_catalog_touch();
 RETURN NEW;
END;
$$;
CREATE FUNCTION shop_catalog_refresh_popularity() RETURNS void LANGUAGE plpgsql AS $$
DECLARE expired text[]; changed integer;
BEGIN
 PERFORM 1 FROM shop_catalog_state WHERE id=true FOR UPDATE;
 WITH removed AS (DELETE FROM shop_catalog_sales_daily WHERE sold_on<(CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date-90 RETURNING product_id)
 SELECT array_agg(DISTINCT product_id) INTO expired FROM removed;
 UPDATE shop_catalog_cards card SET popularity=COALESCE((SELECT sum(quantity) FROM shop_catalog_sales_daily d WHERE d.product_id=card.product_id),0)
 WHERE card.product_id=ANY(expired);
 GET DIAGNOSTICS changed=ROW_COUNT;
 IF changed>0 THEN PERFORM shop_catalog_touch(); END IF;
END;
$$;
CREATE FUNCTION shop_catalog_order_changed() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE old_data jsonb='{}'; new_data jsonb='{}'; old_day date; new_day date; affected text[];
BEGIN
 IF TG_OP<>'INSERT' AND OLD.payment_status='paid' AND OLD.status NOT IN ('canceled','cancel_pending') THEN
  old_data=OLD.data;
  old_day=(OLD.created_at AT TIME ZONE 'UTC')::date;
 END IF;
 IF TG_OP<>'DELETE' AND NEW.payment_status='paid' AND NEW.status NOT IN ('canceled','cancel_pending') THEN
  new_data=NEW.data;
  new_day=(NEW.created_at AT TIME ZONE 'UTC')::date;
 END IF;
 IF old_data='{}'::jsonb AND new_data='{}'::jsonb THEN
  RETURN COALESCE(NEW,OLD);
 END IF;
 WITH deltas AS (
  SELECT line->>'productId' product_id,old_day sold_on,-((line->>'quantity')::bigint) quantity
  FROM jsonb_array_elements(COALESCE(old_data#>'{quote,lines}','[]'::jsonb)) line
  WHERE old_day>=(CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date-90
  UNION ALL
  SELECT line->>'productId',new_day,(line->>'quantity')::bigint
  FROM jsonb_array_elements(COALESCE(new_data#>'{quote,lines}','[]'::jsonb)) line
  WHERE new_day>=(CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date-90
 ), totals AS (
  SELECT d.product_id,d.sold_on,sum(d.quantity) quantity FROM deltas d JOIN shop_products p ON p.id=d.product_id GROUP BY d.product_id,d.sold_on HAVING sum(d.quantity)<>0
 ), applied AS (
  INSERT INTO shop_catalog_sales_daily(product_id,sold_on,quantity) SELECT product_id,sold_on,quantity FROM totals
  ON CONFLICT(product_id,sold_on) DO UPDATE SET quantity=shop_catalog_sales_daily.quantity+excluded.quantity RETURNING product_id
 ) SELECT array_agg(DISTINCT product_id) INTO affected FROM applied;
 DELETE FROM shop_catalog_sales_daily WHERE product_id=ANY(affected) AND quantity=0;
 UPDATE shop_catalog_cards card SET popularity=COALESCE((SELECT sum(quantity) FROM shop_catalog_sales_daily d WHERE d.product_id=card.product_id),0) WHERE card.product_id=ANY(affected);
 IF cardinality(affected)>0 THEN PERFORM shop_catalog_touch(); END IF;
 RETURN COALESCE(NEW,OLD);
END;
$$;
CREATE FUNCTION shop_catalog_settings_changed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 PERFORM 1 FROM shop_catalog_state WHERE id=true FOR UPDATE;
 PERFORM shop_catalog_refresh_settings(NEW.data);
 PERFORM shop_catalog_touch();
 RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER shop_catalog_product_lock BEFORE INSERT OR UPDATE OR DELETE ON shop_products FOR EACH STATEMENT EXECUTE FUNCTION shop_catalog_lock_changed();
CREATE TRIGGER shop_catalog_variant_lock BEFORE INSERT OR UPDATE OR DELETE ON shop_variants FOR EACH STATEMENT EXECUTE FUNCTION shop_catalog_lock_changed();
CREATE TRIGGER shop_catalog_settings_lock BEFORE INSERT OR UPDATE OR DELETE ON shop_settings FOR EACH STATEMENT EXECUTE FUNCTION shop_catalog_lock_changed();
CREATE TRIGGER shop_catalog_order_lock BEFORE INSERT OR UPDATE OR DELETE ON shop_orders FOR EACH STATEMENT EXECUTE FUNCTION shop_catalog_lock_changed();
CREATE TRIGGER shop_catalog_order_change AFTER INSERT OR UPDATE OF data,payment_status,status,created_at OR DELETE ON shop_orders FOR EACH ROW EXECUTE FUNCTION shop_catalog_order_changed();
CREATE TRIGGER shop_catalog_product_change AFTER INSERT OR UPDATE OF data,slug ON shop_products FOR EACH ROW EXECUTE FUNCTION shop_catalog_product_changed();
CREATE TRIGGER shop_catalog_product_delete BEFORE DELETE ON shop_products FOR EACH ROW EXECUTE FUNCTION shop_catalog_product_changed();
CREATE TRIGGER shop_catalog_variant_change AFTER INSERT OR UPDATE OR DELETE ON shop_variants FOR EACH ROW EXECUTE FUNCTION shop_catalog_variant_changed();
CREATE TRIGGER shop_catalog_settings_change AFTER INSERT OR UPDATE ON shop_settings FOR EACH ROW EXECUTE FUNCTION shop_catalog_settings_changed();

-- Existing shops and their seeded catalog are immediately usable after deploy.
SELECT shop_catalog_refresh_product(id) FROM shop_products;
INSERT INTO shop_catalog_sales_daily(product_id,sold_on,quantity)
 SELECT p.id,(o.created_at AT TIME ZONE 'UTC')::date,sum((line->>'quantity')::bigint)
 FROM shop_orders o CROSS JOIN LATERAL jsonb_array_elements(o.data#>'{quote,lines}') line JOIN shop_products p ON p.id=line->>'productId'
 WHERE o.payment_status='paid' AND o.status NOT IN ('canceled','cancel_pending') AND o.created_at>=((CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date-90)::timestamp AT TIME ZONE 'UTC'
 GROUP BY p.id,(o.created_at AT TIME ZONE 'UTC')::date;
UPDATE shop_catalog_cards card SET popularity=COALESCE((SELECT sum(quantity) FROM shop_catalog_sales_daily d WHERE d.product_id=card.product_id),0);
SELECT shop_catalog_refresh_settings(data) FROM shop_settings WHERE id=true;
SELECT shop_catalog_touch();

-- +goose Down
DROP TRIGGER shop_catalog_order_change ON shop_orders;
DROP TRIGGER shop_catalog_order_lock ON shop_orders;
DROP TRIGGER shop_catalog_settings_lock ON shop_settings;
DROP TRIGGER shop_catalog_variant_lock ON shop_variants;
DROP TRIGGER shop_catalog_product_lock ON shop_products;
DROP FUNCTION shop_catalog_order_changed(),shop_catalog_refresh_popularity(),shop_catalog_lock_changed();
DROP TRIGGER shop_catalog_settings_change ON shop_settings;
DROP TRIGGER shop_catalog_variant_change ON shop_variants;
DROP TRIGGER shop_catalog_product_delete ON shop_products;
DROP TRIGGER shop_catalog_product_change ON shop_products;
DROP FUNCTION shop_catalog_settings_changed(),shop_catalog_variant_changed(),shop_catalog_product_changed(),shop_catalog_refresh_settings(jsonb),shop_catalog_public_config(jsonb),shop_catalog_refresh_product(text),shop_catalog_matches(shop_catalog_collections,shop_catalog_cards),shop_catalog_touch(),shop_catalog_labels(jsonb),shop_catalog_normalize(text);
DROP TABLE shop_collection_members,shop_catalog_collections,shop_catalog_cards,shop_catalog_sales_daily,shop_catalog_outbox,shop_catalog_state;
