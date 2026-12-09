-- +goose Up
-- Preserve incomplete legacy drafts exactly. Published combinations still obey
-- the selling minimum, including writes that bypass application validation.
ALTER TABLE shop_variants DROP CONSTRAINT shop_variants_price_check;
ALTER TABLE shop_variants ADD CONSTRAINT shop_variants_price_check CHECK(price>=0);
-- +goose StatementBegin
CREATE FUNCTION shop_check_published_prices() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE target text;
BEGIN
 IF TG_TABLE_NAME='shop_products' THEN target=NEW.id;
 ELSE target=NEW.product_id;
 END IF;
 IF EXISTS (
  SELECT 1 FROM shop_products p JOIN shop_variants v ON v.product_id=p.id
  WHERE p.id=target AND p.data @> '{"active":true}'::jsonb AND v.price<10000
   AND (p.data->'variants') @> jsonb_build_array(jsonb_build_object('id',v.id))
 ) THEN
  RAISE EXCEPTION 'published variant price is below the selling minimum'
   USING ERRCODE='23514',CONSTRAINT='shop_published_variant_price';
 END IF;
 RETURN NEW;
END;
$$;
-- +goose StatementEnd
-- Product JSON and physical variant rows are saved in the same transaction.
-- Check the final state so correcting a draft while publishing remains atomic.
CREATE CONSTRAINT TRIGGER shop_product_price_floor AFTER INSERT OR UPDATE ON shop_products
 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION shop_check_published_prices();
CREATE CONSTRAINT TRIGGER shop_variant_price_floor AFTER INSERT OR UPDATE ON shop_variants
 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION shop_check_published_prices();

-- +goose Down
DROP TRIGGER shop_variant_price_floor ON shop_variants;
DROP TRIGGER shop_product_price_floor ON shop_products;
DROP FUNCTION shop_check_published_prices();
ALTER TABLE shop_variants DROP CONSTRAINT shop_variants_price_check;
-- Rollback deliberately refuses to discard or rewrite low-priced drafts.
ALTER TABLE shop_variants ADD CONSTRAINT shop_variants_price_check CHECK(price>=10000);
