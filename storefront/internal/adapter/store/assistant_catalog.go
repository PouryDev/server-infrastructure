package store

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

type assistantCatalogCursor struct {
	Revision int64  `json:"r"`
	After    string `json:"a"`
}

// AssistantCatalogPage uses revision-bound ID keyset pagination. Each page's
// revision and authoritative variant values come from one SQL statement snapshot.
// A catalog mutation between pages invalidates the cursor instead of publishing
// a mixed snapshot; Gapchi retains its previous snapshot and retries the pull.
func (s *Store) AssistantCatalogPage(ctx context.Context, cursor string, limit int) ([]shop.Product, string, error) {
	products := []shop.Product{}
	if limit < 1 || limit > 100 || len(cursor) > 512 {
		return products, "", shop.ErrInvalid
	}
	var requested assistantCatalogCursor
	if cursor != "" {
		encoded, ok := strings.CutPrefix(cursor, "c1.")
		if !ok {
			return products, "", shop.ErrInvalid
		}
		raw, err := base64.RawURLEncoding.DecodeString(encoded)
		if err != nil || json.Unmarshal(raw, &requested) != nil || requested.Revision < 1 || requested.After == "" || len(requested.After) > 200 {
			return products, "", shop.ErrInvalid
		}
	}
	var revision int64
	var raw []byte
	err := s.DB.Querier(ctx).QueryRow(ctx, `SELECT state.revision,COALESCE((
 SELECT jsonb_agg(page.data ORDER BY page.id) FROM (
 SELECT p.id,p.data || jsonb_build_object('variants', COALESCE((
 SELECT jsonb_agg(j || jsonb_build_object('price',v.price,'stock',v.stock) ORDER BY j->>'id')
 FROM jsonb_array_elements(p.data->'variants') j
 JOIN shop_variants v ON v.id=j->>'id' AND v.product_id=p.id
 ),'[]'::jsonb)) AS data FROM shop_products p
 WHERE p.id>$1 AND p.data->>'active'='true' AND ($3::bigint=0 OR state.revision=$3)
 ORDER BY p.id LIMIT $2
 ) page),'[]'::jsonb) FROM shop_catalog_state state WHERE state.id=true`, requested.After, limit+1, requested.Revision).Scan(&revision, &raw)
	if err != nil {
		return products, "", err
	}
	if requested.Revision != 0 && revision != requested.Revision {
		return products, "", fmt.Errorf("%w: کاتالوگ هنگام همگام‌سازی تغییر کرد؛ دریافت را دوباره آغاز کنید", shop.ErrConflict)
	}
	if err := json.Unmarshal(raw, &products); err != nil {
		return products, "", err
	}
	next := ""
	if len(products) > limit {
		products = products[:limit]
		encoded, err := json.Marshal(assistantCatalogCursor{Revision: revision, After: products[len(products)-1].ID})
		if err != nil {
			return products, "", err
		}
		next = "c1." + base64.RawURLEncoding.EncodeToString(encoded)
	}
	return products, next, nil
}
