-- +goose Up
-- Registration is no longer a notification event. Only the application path
-- that commits successful server-side gateway verification may enqueue one.
DROP TRIGGER shop_queue_order_notification ON shop_orders;
DROP FUNCTION shop_queue_order_notification();
ALTER TABLE shop_order_notifications ADD COLUMN verified boolean NOT NULL DEFAULT false;
CREATE INDEX shop_audit_payment_verified ON shop_audit(subject) WHERE actor='gateway' AND action='payment.verified';
UPDATE shop_order_notifications SET state='suppressed',configuration='{}'::jsonb,
 lease='',leased_until='-infinity',last_error_code=''
 WHERE state IN ('pending','failed');
-- Keep sent rows as deduplication tombstones. A legacy unsent/suppressed row
-- may later be promoted exactly once by its first verified payment transition.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION shop_retry_order_notifications() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE config jsonb;
BEGIN
 config := NEW.data->'orderNotifications';
 IF config IS DISTINCT FROM OLD.data->'orderNotifications' AND config->>'enabled'='true' THEN
  UPDATE shop_order_notifications SET state='pending',available_at=clock_timestamp(),lease='',leased_until='-infinity'
   WHERE state='failed' AND verified
    AND configuration->>'provider'=config->>'provider' AND configuration->>'groupId'=config->>'groupId';
 END IF;
 RETURN NEW;
END;
$$;
-- +goose StatementEnd

-- +goose Down
DROP INDEX shop_audit_payment_verified;
ALTER TABLE shop_order_notifications DROP COLUMN verified;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION shop_retry_order_notifications() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE config jsonb;
BEGIN
 config := NEW.data->'orderNotifications';
 IF config IS DISTINCT FROM OLD.data->'orderNotifications' AND config->>'enabled'='true' THEN
  UPDATE shop_order_notifications SET state='pending',available_at=clock_timestamp(),lease='',leased_until='-infinity'
   WHERE state='failed' AND configuration->>'provider'=config->>'provider' AND configuration->>'groupId'=config->>'groupId';
 END IF;
 RETURN NEW;
END;
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION shop_queue_order_notification() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE config jsonb;
BEGIN
 SELECT data->'orderNotifications' INTO config FROM shop_settings WHERE id=true;
 IF config->>'enabled'='true' AND config->>'provider' IN ('telegram','bale')
  AND COALESCE(config->>'botToken','')<>'' AND COALESCE(config->>'groupId','')<>'' THEN
  INSERT INTO shop_order_notifications(id,configuration) VALUES(NEW.id,config) ON CONFLICT(id) DO NOTHING;
 END IF;
 RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER shop_queue_order_notification AFTER INSERT ON shop_orders FOR EACH ROW EXECUTE FUNCTION shop_queue_order_notification();
