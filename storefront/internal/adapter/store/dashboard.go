package store

import (
	"context"
	"encoding/json"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

// Dashboard aggregates bounded reporting windows in one PostgreSQL statement,
// so KPIs, chart buckets and operational counts use the same MVCC snapshot.
func (s *Store) Dashboard(ctx context.Context, period shop.DashboardPeriod, enabled bool) (shop.Dashboard, error) {
	const statement = `WITH periods(id,starts,ends) AS (
	 VALUES ('current',$1::timestamptz,$2::timestamptz),('previous',$3::timestamptz,$4::timestamptz)
	), order_stats AS (
	 SELECT p.id,count(o.id) orders,
	 count(o.id) FILTER(WHERE o.payment_status='paid' AND o.status NOT IN ('canceled','cancel_pending')) paid,
	 count(o.id) FILTER(WHERE o.payment_status NOT IN ('paid','refunded')) unpaid,
	 COALESCE(sum(o.total) FILTER(WHERE o.payment_status='paid' AND o.status NOT IN ('canceled','cancel_pending')),0) revenue,
	 COALESCE(sum((o.data#>>'{quote,discount}')::bigint) FILTER(WHERE o.payment_status='paid' AND o.status NOT IN ('canceled','cancel_pending')),0) discounts
	 FROM periods p LEFT JOIN shop_orders o ON $5 AND o.created_at>=p.starts AND o.created_at<p.ends GROUP BY p.id
	), event_stats AS (
	 SELECT p.id,count(DISTINCT e.session) FILTER(WHERE e.kind='page_view') visitors,
	 count(e.id) FILTER(WHERE e.kind='page_view') views,count(e.id) FILTER(WHERE e.kind='add_to_cart') adds,
	 count(e.id) FILTER(WHERE e.kind='begin_checkout') checkouts
	 FROM periods p LEFT JOIN shop_events e ON $5 AND e.created_at>=p.starts AND e.created_at<p.ends GROUP BY p.id
	), metrics AS (
	 SELECT o.id,jsonb_build_object('orders',o.orders,'paid',o.paid,'unpaid',o.unpaid,'revenue',o.revenue,'discounts',o.discounts,
	 'visitors',e.visitors,'views',e.views,'adds',e.adds,'checkouts',e.checkouts,
	 'aov',CASE WHEN o.paid>0 THEN trunc(o.revenue/o.paid)::bigint ELSE 0 END,
	 'conversion',CASE WHEN o.orders>0 THEN round(o.paid*100.0/o.orders,2) ELSE 0 END) data
	 FROM order_stats o JOIN event_stats e USING(id)
	), paid_orders AS MATERIALIZED (
	 SELECT id,gateway,total,data,created_at FROM shop_orders
	 WHERE $5 AND created_at>=$1 AND created_at<$2 AND payment_status='paid' AND status NOT IN ('canceled','cancel_pending')
	), lines AS MATERIALIZED (
	 SELECT line->>'productId' product_id,COALESCE(NULLIF(p.data->>'name',''),line->>'name','محصول حذف‌شده') name,
	 COALESCE(NULLIF(p.data->>'category',''),'بدون دسته‌بندی') category,
	 (line->>'quantity')::bigint quantity,(line->>'price')::bigint*(line->>'quantity')::bigint revenue
	 FROM paid_orders o CROSS JOIN LATERAL jsonb_array_elements(COALESCE(o.data#>'{quote,lines}','[]'::jsonb)) line
	 LEFT JOIN shop_catalog_cards p ON p.product_id=line->>'productId'
	), order_days AS (
	 SELECT (created_at AT TIME ZONE 'Asia/Tehran')::date AS bucket_day,count(*) orders,
	 count(*) FILTER(WHERE payment_status='paid' AND status NOT IN ('canceled','cancel_pending')) paid,
	 count(*) FILTER(WHERE payment_status NOT IN ('paid','refunded')) unpaid,
	 COALESCE(sum(total) FILTER(WHERE payment_status='paid' AND status NOT IN ('canceled','cancel_pending')),0) revenue
	 FROM shop_orders WHERE $5 AND created_at>=$1 AND created_at<$2 GROUP BY 1
	), event_days AS (
	 SELECT (created_at AT TIME ZONE 'Asia/Tehran')::date AS bucket_day,count(DISTINCT session) visitors
	 FROM shop_events WHERE $5 AND kind='page_view' AND created_at>=$1 AND created_at<$2 GROUP BY 1
	), stock AS (
	 SELECT available,COALESCE((SELECT sum((v->>'stock')::bigint) FROM jsonb_array_elements(card.data->'variants') v),0) quantity
	 FROM shop_catalog_cards card WHERE active
	), operations AS (
	 SELECT jsonb_build_object(
	 'awaitingPayment',count(*) FILTER(WHERE status='awaiting_payment' AND payment_status='pending' AND expires_at>now()),
	 'processing',count(*) FILTER(WHERE status='processing' AND payment_status='paid'),
	 'readyForPickup',count(*) FILTER(WHERE status='ready_for_pickup' AND payment_status='paid'),
	 'shipped',count(*) FILTER(WHERE status='shipped' AND payment_status='paid'),
	 'returnsPending',(SELECT count(*) FROM shop_returns WHERE data->>'status'='requested'),
	 'activeProducts',(SELECT count(*) FROM stock),'outOfStock',(SELECT count(*) FROM stock WHERE NOT available),
	 'lowStock',(SELECT count(*) FROM stock WHERE available AND quantity BETWEEN 1 AND 3)) data
	 FROM shop_orders WHERE status IN ('awaiting_payment','processing','ready_for_pickup','shipped')
	) SELECT jsonb_build_object(
	 'current',CASE WHEN $5 THEN (SELECT data FROM metrics WHERE id='current') ELSE NULL END,
	 'previous',CASE WHEN $5 THEN (SELECT data FROM metrics WHERE id='previous') ELSE NULL END,
	 'operations',(SELECT data FROM operations),
	 'daily',CASE WHEN $5 THEN COALESCE((SELECT jsonb_agg(jsonb_build_object('date',to_char(d.bucket_day,'YYYY-MM-DD'),
	 'revenue',COALESCE(o.revenue,0),'orders',COALESCE(o.orders,0),'paid',COALESCE(o.paid,0),'unpaid',COALESCE(o.unpaid,0),'visitors',COALESCE(e.visitors,0)) ORDER BY d.bucket_day)
	 FROM generate_series(($1::timestamptz AT TIME ZONE 'Asia/Tehran')::date,($2::timestamptz AT TIME ZONE 'Asia/Tehran')::date,interval '1 day') d(bucket_day)
	 LEFT JOIN order_days o ON o.bucket_day=d.bucket_day::date LEFT JOIN event_days e ON e.bucket_day=d.bucket_day::date),'[]'::jsonb) ELSE '[]'::jsonb END,
	 'topProducts',COALESCE((SELECT jsonb_agg(to_jsonb(t) ORDER BY t.quantity DESC,t.id) FROM (
	 SELECT product_id id,name,sum(quantity) quantity,sum(revenue) revenue FROM lines GROUP BY product_id,name ORDER BY sum(quantity) DESC,product_id LIMIT 10) t),'[]'::jsonb),
	 'categories',COALESCE((SELECT jsonb_agg(to_jsonb(t) ORDER BY t.revenue DESC,t.name) FROM (
	 SELECT category name,sum(quantity) quantity,sum(revenue) revenue FROM lines GROUP BY category ORDER BY sum(revenue) DESC,category LIMIT 10) t),'[]'::jsonb),
	 'gateways',COALESCE((SELECT jsonb_agg(to_jsonb(t) ORDER BY t.revenue DESC,t.id) FROM (
	 SELECT gateway id,count(*) orders,sum(total) revenue FROM paid_orders GROUP BY gateway ORDER BY sum(total) DESC,gateway LIMIT 20) t),'[]'::jsonb))`
	var raw []byte
	var out shop.Dashboard
	err := s.DB.Querier(ctx).QueryRow(ctx, statement, period.From, period.To, period.PreviousFrom, period.PreviousTo, enabled).Scan(&raw)
	if err == nil {
		err = json.Unmarshal(raw, &out)
	}
	return out, err
}
