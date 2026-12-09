package store

import (
	"context"
	"encoding/json"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

// CatalogTaxonomy returns one public snapshot for the versioned catalog cache.
// Counts include published products, not hidden drafts. No settings are loaded.
func (s *Store) CatalogTaxonomy(ctx context.Context) (shop.Taxonomy, int64, error) {
	var raw []byte
	var revision int64
	out := shop.Taxonomy{Categories: []shop.Category{}, Brands: []shop.Brand{}}
	err := s.DB.Querier(ctx).QueryRow(ctx, `WITH RECURSIVE visible AS (
	 SELECT c.* FROM shop_categories c WHERE c.active AND c.parent_id IS NULL
	 UNION ALL SELECT c.* FROM shop_categories c JOIN visible parent ON c.parent_id=parent.id WHERE c.active
	), category_counts AS (
	 SELECT path.label,count(*) n FROM shop_catalog_cards card CROSS JOIN LATERAL unnest(card.category_path) path(label) WHERE card.active GROUP BY path.label
	), brand_counts AS (
	 SELECT p.brand_id,count(*) n FROM shop_products p JOIN shop_catalog_cards card ON card.product_id=p.id WHERE card.active AND p.brand_id IS NOT NULL GROUP BY p.brand_id
	)
	 SELECT state.revision,jsonb_build_object('revision',state.revision,'categories',
	 COALESCE((SELECT jsonb_agg(`+categoryJSON+`||jsonb_build_object('productCount',COALESCE(counts.n,0),'image',
	 COALESCE(NULLIF(c.image,''),(SELECT card.data->>'image' FROM shop_catalog_cards card WHERE card.category_path @> ARRAY[c.normalized_name]::text[] AND card.active ORDER BY card.created_at DESC,card.product_id LIMIT 1),'')) ORDER BY c.position,c.name,c.id)
	 FROM visible c LEFT JOIN category_counts counts ON counts.label=c.normalized_name),'[]'::jsonb),
	 'brands',COALESCE((SELECT jsonb_agg(`+brandJSON+`||jsonb_build_object('productCount',COALESCE(counts.n,0)) ORDER BY b.position,b.name,b.id)
	 FROM shop_brands b LEFT JOIN brand_counts counts ON counts.brand_id=b.id WHERE b.active),'[]'::jsonb))
	 FROM shop_catalog_state state WHERE state.id=true`).Scan(&revision, &raw)
	if err == nil {
		err = json.Unmarshal(raw, &out)
	}
	return out, revision, missing(err)
}
