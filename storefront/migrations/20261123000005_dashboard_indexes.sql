-- +goose Up
CREATE INDEX shop_orders_dashboard_status ON shop_orders(status,created_at DESC);
CREATE INDEX shop_orders_dashboard_paid ON shop_orders(created_at DESC) WHERE payment_status='paid' AND status NOT IN ('canceled','cancel_pending');
CREATE INDEX shop_returns_dashboard_pending ON shop_returns(created_at DESC) WHERE data->>'status'='requested';
-- +goose Down
DROP INDEX shop_returns_dashboard_pending,shop_orders_dashboard_paid,shop_orders_dashboard_status;
