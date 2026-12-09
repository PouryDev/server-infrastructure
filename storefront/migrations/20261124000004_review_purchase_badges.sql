-- +goose Up
-- Existing reviews were restricted to purchasers; derive their badge from real
-- paid orders instead of trusting old JSON or treating future users as buyers.
UPDATE shop_reviews r SET data=jsonb_set(r.data,'{verifiedPurchase}',to_jsonb(EXISTS(
 SELECT 1 FROM shop_orders o WHERE o.user_id=r.user_id AND o.payment_status='paid'
 AND o.status IN ('processing','shipped','completed')
 AND o.data->'quote'->'lines' @> jsonb_build_array(jsonb_build_object('productId',r.product_id))
))) WHERE NOT (r.data ? 'verifiedPurchase');

-- +goose Down
UPDATE shop_reviews SET data=data-'verifiedPurchase';
