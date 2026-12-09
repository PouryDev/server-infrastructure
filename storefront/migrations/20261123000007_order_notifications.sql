-- +goose Up
-- One durable event per newly inserted order; enabling notifications never
-- backfills historical orders. Configuration contains the already encrypted
-- bot token and is discarded after successful/suppressed delivery.
CREATE TABLE shop_order_notifications (
 id text PRIMARY KEY REFERENCES shop_orders(id) ON DELETE CASCADE,
 configuration jsonb NOT NULL,
 state text NOT NULL DEFAULT 'pending' CHECK(state IN ('pending','sent','failed','suppressed')),
 attempts integer NOT NULL DEFAULT 0,
 available_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 lease text NOT NULL DEFAULT '',
 leased_until timestamptz NOT NULL DEFAULT '-infinity',
 last_error_code text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 sent_at timestamptz
);
CREATE INDEX shop_order_notifications_ready ON shop_order_notifications(available_at,leased_until) WHERE state='pending';
CREATE INDEX shop_order_notifications_state ON shop_order_notifications(state);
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
-- +goose StatementBegin
CREATE FUNCTION shop_retry_order_notifications() RETURNS trigger LANGUAGE plpgsql AS $$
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
CREATE TRIGGER shop_retry_order_notifications AFTER UPDATE OF data ON shop_settings FOR EACH ROW EXECUTE FUNCTION shop_retry_order_notifications();

-- +goose Down
DROP TRIGGER shop_retry_order_notifications ON shop_settings;
DROP FUNCTION shop_retry_order_notifications();
DROP TRIGGER shop_queue_order_notification ON shop_orders;
DROP FUNCTION shop_queue_order_notification();
DROP TABLE shop_order_notifications;
