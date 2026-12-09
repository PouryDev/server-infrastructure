-- +goose Up
-- JSON null is an older empty-list representation; category rename rules use
-- array operations and need the canonical empty array representation.
UPDATE shop_settings SET data=jsonb_set(data,'{collections}','[]'::jsonb)
 WHERE data->'collections'='null'::jsonb;
-- +goose StatementBegin
CREATE FUNCTION shop_campaign_category_rename() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF OLD.name IS DISTINCT FROM NEW.name THEN
  UPDATE shop_campaigns SET data=jsonb_set(data,'{categories}',
   (SELECT COALESCE(jsonb_agg(CASE WHEN shop_catalog_normalize(label)=shop_catalog_normalize(OLD.name)
    THEN shop_catalog_normalize(NEW.name) ELSE label END),'[]'::jsonb)
    FROM jsonb_array_elements_text(COALESCE(data->'categories','[]'::jsonb)) labels(label)))
   WHERE COALESCE(data->'categories','[]'::jsonb) ? shop_catalog_normalize(OLD.name);
 END IF;
 RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER shop_campaign_category_rename AFTER UPDATE OF name ON shop_categories FOR EACH ROW EXECUTE FUNCTION shop_campaign_category_rename();

-- +goose Down
DROP TRIGGER shop_campaign_category_rename ON shop_categories;
DROP FUNCTION shop_campaign_category_rename();
