package store

import (
	"context"
	"encoding/json"
	"strings"
	"unicode"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

func managementPattern(value string) string {
	value = managementSearch(value)
	return "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value) + "%"
}

func managementSearch(value string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= '۰' && r <= '۹':
			return '0' + r - '۰'
		case r >= '٠' && r <= '٩':
			return '0' + r - '٠'
		default:
			return r
		}
	}, shop.NormalizeCatalogLabel(value))
}

func managementPhonePattern(value string) string {
	value = managementSearch(value)
	hasDigit, valid := false, true
	compact := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			hasDigit = true
			return r
		}
		if r == '+' {
			return r
		}
		if unicode.IsSpace(r) || strings.ContainsRune("-()", r) {
			return -1
		}
		valid = false
		return r
	}, value)
	if !valid || !hasDigit {
		return managementPattern(value)
	}
	switch {
	case strings.HasPrefix(compact, "09"):
		compact = "+98" + compact[1:]
	case strings.HasPrefix(compact, "00989"):
		compact = "+" + compact[2:]
	case strings.HasPrefix(compact, "989"):
		compact = "+" + compact
	}
	return managementPattern(compact)
}

// ManagementProductsPage returns a count and a bounded page in one snapshot.
// Only returned products load full metadata; live card variants overlay stock.
func (s *Store) ManagementProductsPage(ctx context.Context, q shop.ManagementQuery) (shop.ManagementProductsPage, error) {
	q, err := q.Normalized("products")
	out := shop.ManagementProductsPage{Products: []shop.Product{}, ManagementPage: shop.ManagementPage{Page: q.Page, Limit: q.Limit}}
	if err != nil {
		return out, err
	}
	var raw []byte
	err = s.DB.Querier(ctx).QueryRow(ctx, `WITH matched AS MATERIALIZED (
	 SELECT card.product_id,p.updated_at FROM shop_catalog_cards card JOIN shop_products p ON p.id=card.product_id
	 WHERE ($1='' OR $1='active' AND card.active OR $1='draft' AND NOT card.active OR $1='out' AND card.active AND NOT card.available)
	 AND ($2='%%' OR translate(card.search_text,'۰۱۲۳۴۵۶۷۸۹٠١٢٣٤٥٦٧٨٩','01234567890123456789') LIKE $2 OR lower(card.product_id) LIKE $2
	 OR EXISTS(SELECT 1 FROM jsonb_array_elements(card.data->'variants') v WHERE translate(lower(COALESCE(v->>'sku','')),'۰۱۲۳۴۵۶۷۸۹٠١٢٣٤٥٦٧٨٩','01234567890123456789') LIKE $2))
	), selected AS (
	 SELECT product_id,updated_at FROM matched ORDER BY updated_at DESC,product_id LIMIT $3 OFFSET $4
	)
	 SELECT (SELECT count(*) FROM matched),COALESCE((SELECT jsonb_agg(p.data||jsonb_build_object('variants',card.data->'variants','createdAt',p.created_at,'updatedAt',p.updated_at) ORDER BY selected.updated_at DESC,selected.product_id)
	 FROM selected JOIN shop_products p ON p.id=selected.product_id JOIN shop_catalog_cards card ON card.product_id=selected.product_id),'[]'::jsonb)`, q.Status, managementPattern(q.Q), q.Limit, (q.Page-1)*q.Limit).Scan(&out.Total, &raw)
	if err == nil {
		err = json.Unmarshal(raw, &out.Products)
	}
	out.HasMore = q.Page*q.Limit < out.Total
	return out, err
}

// ManagementOrdersPage separates unpaid orders before counting and pagination.
// Refunded orders remain in the ordinary history because they were paid.
func (s *Store) ManagementOrdersPage(ctx context.Context, q shop.ManagementQuery) (shop.ManagementOrdersPage, error) {
	q, err := q.Normalized("orders")
	out := shop.ManagementOrdersPage{Orders: []shop.Order{}, ManagementPage: shop.ManagementPage{Page: q.Page, Limit: q.Limit}}
	if err != nil {
		return out, err
	}
	var raw []byte
	err = s.DB.Querier(ctx).QueryRow(ctx, `WITH matched AS MATERIALIZED (
	 SELECT id,created_at FROM shop_orders o WHERE ($1='' OR o.status=$1)
	 AND (($6='paid' AND o.payment_status IN ('paid','refunded')) OR ($6='unpaid' AND o.payment_status NOT IN ('paid','refunded')))
	 AND ($6='unpaid' OR $1 NOT IN ('processing','shipped','ready_for_pickup','completed') OR o.payment_status='paid')
	 AND ($2='%%' OR lower(o.id) LIKE $2 OR translate(shop_catalog_normalize(COALESCE(o.data#>>'{address,name}','')),'۰۱۲۳۴۵۶۷۸۹٠١٢٣٤٥٦٧٨٩','01234567890123456789') LIKE $2
	 OR COALESCE(o.data#>>'{address,phone}','') LIKE $3 OR COALESCE(o.data->>'phone','') LIKE $3
	 OR translate(lower(COALESCE(o.data#>>'{shipment,trackingCode}','')),'۰۱۲۳۴۵۶۷۸۹٠١٢٣٤٥٦٧٨٩','01234567890123456789') LIKE $2)
	), selected AS (
	 SELECT id,created_at FROM matched ORDER BY created_at DESC,id DESC LIMIT $4 OFFSET $5
	)
	 SELECT (SELECT count(*) FROM matched),COALESCE((SELECT jsonb_agg(o.data||jsonb_build_object('status',o.status,'paymentStatus',o.payment_status,'createdAt',o.created_at,'expiresAt',o.expires_at) ORDER BY selected.created_at DESC,selected.id DESC)
	 FROM selected JOIN shop_orders o ON o.id=selected.id),'[]'::jsonb)`, q.Status, managementPattern(q.Q), managementPhonePattern(q.Q), q.Limit, (q.Page-1)*q.Limit, q.Payment).Scan(&out.Total, &raw)
	if err == nil {
		err = json.Unmarshal(raw, &out.Orders)
	}
	out.HasMore = q.Page*q.Limit < out.Total
	return out, err
}
