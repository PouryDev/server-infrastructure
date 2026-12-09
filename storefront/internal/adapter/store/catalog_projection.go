package store

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/google/uuid"
)

// CatalogRevision identifies the durable, public projection snapshot. Triggers
// advance it in the transaction that changes products, stock or settings.
func (s *Store) CatalogRevision(ctx context.Context) (int64, error) {
	var revision int64
	err := s.DB.Querier(ctx).QueryRow(ctx, "SELECT revision FROM shop_catalog_state WHERE id=true").Scan(&revision)
	return revision, missing(err)
}

func (s *Store) CatalogConfig(ctx context.Context) (shop.Settings, int64, error) {
	var raw []byte
	var settings shop.Settings
	var revision int64
	err := s.DB.Querier(ctx).QueryRow(ctx, "SELECT config,revision FROM shop_catalog_state WHERE id=true").Scan(&raw, &revision)
	if err == nil {
		err = json.Unmarshal(raw, &settings)
	}
	return settings, revision, missing(err)
}

func (s *Store) CatalogCollections(ctx context.Context) ([]shop.CollectionSummary, int64, error) {
	var raw []byte
	var revision int64
	items := []shop.CollectionSummary{}
	err := s.DB.Querier(ctx).QueryRow(ctx, `SELECT state.revision,
	 COALESCE((SELECT jsonb_agg(jsonb_build_object('collection',c.data,'count',c.product_count,'preview',
	  COALESCE((SELECT jsonb_agg(preview.data ORDER BY preview.position,preview.created_at DESC,preview.product_id) FROM (
	    SELECT card.data,m.position,card.created_at,card.product_id FROM shop_collection_members m JOIN shop_catalog_cards card ON card.product_id=m.product_id
	    WHERE m.collection_id=c.id ORDER BY m.position,card.created_at DESC,card.product_id LIMIT 6
	  ) preview),'[]'::jsonb)) ORDER BY c.position,c.id)
	 FROM shop_catalog_collections c WHERE c.active),'[]'::jsonb)
	 FROM shop_catalog_state state WHERE state.id=true`).Scan(&revision, &raw)
	if err == nil {
		err = json.Unmarshal(raw, &items)
	}
	return items, revision, missing(err)
}

// CatalogLiveCards also returns the revision for the same statement snapshot.
// A cache can detect newly eligible members even when none of its old preview
// IDs disappeared. No stock is trusted merely because it was in Redis.
func (s *Store) CatalogLiveCards(ctx context.Context, ids []string) (map[string]shop.ProductCard, int64, error) {
	if len(ids) > 1000 {
		return nil, 0, shop.ErrInvalid
	}
	var raw []byte
	var revision int64
	err := s.DB.Querier(ctx).QueryRow(ctx, `SELECT revision,
	 COALESCE((SELECT jsonb_agg(data ORDER BY product_id) FROM shop_catalog_cards WHERE active AND product_id=ANY($1::text[])),'[]'::jsonb)
	 FROM shop_catalog_state WHERE id=true`, ids).Scan(&revision, &raw)
	if err != nil {
		return nil, revision, missing(err)
	}
	cards := []shop.ProductCard{}
	if err = json.Unmarshal(raw, &cards); err != nil {
		return nil, revision, err
	}
	byID := make(map[string]shop.ProductCard, len(cards))
	for _, card := range cards {
		byID[card.ID] = card
	}
	return byID, revision, nil
}

type catalogCursor struct {
	Offset int    `json:"o"`
	Query  string `json:"q"`
}

func catalogPagination(q shop.CatalogQuery) (int, int, string, error) {
	if q.Limit == 0 {
		q.Limit = 24
	}
	if q.Limit < 1 || q.Limit > 100 || len(q.Cursor) > 400 || len(q.Search) > 300 || len(q.Category) > 200 || len(q.Brand) > 200 || len(q.Tag) > 200 || len(q.Size) > 80 || len(q.Color) > 80 || q.Min < 0 || q.Max < 0 || q.Min > 1_000_000_000_000 || q.Max > 1_000_000_000_000 || q.Max > 0 && q.Min > q.Max {
		return 0, 0, "", shop.ErrInvalid
	}
	cursor := q.Cursor
	q.Cursor = ""
	body, _ := json.Marshal(q)
	hash := sha256.Sum256(body)
	fingerprint := hex.EncodeToString(hash[:8])
	offset := 0
	if cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(cursor)
		if err != nil {
			return 0, 0, "", shop.ErrInvalid
		}
		var parsed catalogCursor
		if json.Unmarshal(raw, &parsed) != nil || parsed.Offset < 0 || parsed.Offset > 1_000_000 || parsed.Query != fingerprint {
			return 0, 0, "", shop.ErrInvalid
		}
		offset = parsed.Offset
	}
	return q.Limit, offset, fingerprint, nil
}

func catalogNextCursor(offset, count, total int, fingerprint string) string {
	if count == 0 || offset+count >= total {
		return ""
	}
	raw, _ := json.Marshal(catalogCursor{Offset: offset + count, Query: fingerprint})
	return base64.RawURLEncoding.EncodeToString(raw)
}

// All SQL identifiers and order clauses below are hardcoded. User values are
// exclusively parameters, including Persian category/tag names and search text.
func catalogFilters(q shop.CatalogQuery, args *[]any) (string, string, error) {
	where := []string{"card.active"}
	add := func(clause string, value any) {
		*args = append(*args, value)
		where = append(where, fmt.Sprintf(clause, len(*args)))
	}
	if q.Available {
		where = append(where, "card.available")
	}
	if q.Discounted {
		where = append(where, "card.discount>0")
	}
	if q.Category != "" {
		add("card.category_path @> ARRAY[$%d]::text[]", shop.NormalizeCatalogLabel(q.Category))
	}
	if q.Brand != "" {
		add("card.brand=$%d", shop.NormalizeCatalogLabel(q.Brand))
	}
	if q.Tag != "" {
		add("card.tags @> ARRAY[$%d]::text[]", shop.NormalizeCatalogLabel(q.Tag))
	}
	if q.Size != "" {
		add("card.sizes @> ARRAY[$%d]::text[]", shop.NormalizeCatalogLabel(q.Size))
	}
	if q.Color != "" {
		add("card.colors @> ARRAY[$%d]::text[]", shop.NormalizeCatalogLabel(q.Color))
	}
	if q.Search != "" {
		// Parse with the same dictionary as the GIN index, then require every
		// lexeme as a prefix. PostgreSQL's vector serializer quotes lexemes,
		// so punctuation/operators in user input cannot become query syntax.
		add(`to_tsvector('simple',card.search_text) @@ (
		 SELECT COALESCE(string_agg(array_to_tsvector(ARRAY[term])::text || ':*',' & '),'')::tsquery
		 FROM unnest(tsvector_to_array(to_tsvector('simple',$%d))) AS tokens(term)
		)`, shop.NormalizeCatalogLabel(q.Search))
	}
	if q.Min != 0 {
		add("card.price >= $%d", q.Min)
	}
	if q.Max != 0 {
		add("card.price <= $%d", q.Max)
	}
	order := "card.created_at DESC,card.product_id"
	switch q.Sort {
	case "", "newest":
	case "price-asc":
		order = "card.price ASC,card.product_id"
	case "price-desc":
		order = "card.price DESC,card.product_id"
	case "popular":
		order = "card.popularity DESC,card.created_at DESC,card.product_id"
	case "discount":
		order = "card.discount DESC,card.created_at DESC,card.product_id"
	default:
		return "", "", shop.ErrInvalid
	}
	return strings.Join(where, " AND "), order, nil
}

func (s *Store) CatalogProductsPage(ctx context.Context, q shop.CatalogQuery) (shop.CatalogPage, error) {
	if q.Collection != "" {
		page, err := s.CatalogCollectionPage(ctx, q.Collection, q)
		return shop.CatalogPage{Products: page.Products, Total: page.Total, NextCursor: page.NextCursor, Revision: page.Revision}, err
	}
	limit, offset, fingerprint, err := catalogPagination(q)
	if err != nil {
		return shop.CatalogPage{}, err
	}
	args := []any{}
	where, order, err := catalogFilters(q, &args)
	if err != nil {
		return shop.CatalogPage{}, err
	}
	args = append(args, limit, offset)
	statement := fmt.Sprintf(`SELECT state.revision,
	 (SELECT count(*) FROM shop_catalog_cards card WHERE %s),
	 COALESCE((SELECT jsonb_agg(page.data ORDER BY page.ordinal) FROM (
	  SELECT card.data,row_number() OVER(ORDER BY %s) ordinal FROM shop_catalog_cards card WHERE %s ORDER BY %s LIMIT $%d OFFSET $%d
	 ) page),'[]'::jsonb) FROM shop_catalog_state state WHERE state.id=true`, where, order, where, order, len(args)-1, len(args))
	page := shop.CatalogPage{Products: []shop.ProductCard{}}
	var raw []byte
	err = s.DB.Querier(ctx).QueryRow(ctx, statement, args...).Scan(&page.Revision, &page.Total, &raw)
	if err == nil {
		err = json.Unmarshal(raw, &page.Products)
	}
	page.NextCursor = catalogNextCursor(offset, len(page.Products), page.Total, fingerprint)
	return page, missing(err)
}

func (s *Store) CatalogCollectionPage(ctx context.Context, slug string, q shop.CatalogQuery) (shop.CollectionPage, error) {
	q.Collection = slug
	limit, offset, fingerprint, err := catalogPagination(q)
	if err != nil || len(slug) > 100 {
		return shop.CollectionPage{}, shop.ErrInvalid
	}
	args := []any{slug}
	where, order, err := catalogFilters(q, &args)
	if err != nil {
		return shop.CollectionPage{}, err
	}
	if q.Sort == "" {
		order = "m.position," + order
	}
	args = append(args, limit, offset)
	statement := fmt.Sprintf(`SELECT state.revision,c.data,
	 (SELECT count(*) FROM shop_collection_members m JOIN shop_catalog_cards card ON card.product_id=m.product_id WHERE m.collection_id=c.id AND %s),
	 COALESCE((SELECT jsonb_agg(page.data ORDER BY page.ordinal) FROM (
	  SELECT card.data,row_number() OVER(ORDER BY %s) ordinal FROM shop_collection_members m JOIN shop_catalog_cards card ON card.product_id=m.product_id
	  WHERE m.collection_id=c.id AND %s ORDER BY %s LIMIT $%d OFFSET $%d
	 ) page),'[]'::jsonb)
	 FROM shop_catalog_collections c CROSS JOIN shop_catalog_state state WHERE c.slug=$1 AND c.active AND state.id=true`, where, order, where, order, len(args)-1, len(args))
	page := shop.CollectionPage{Products: []shop.ProductCard{}}
	var collectionRaw, raw []byte
	err = s.DB.Querier(ctx).QueryRow(ctx, statement, args...).Scan(&page.Revision, &collectionRaw, &page.Total, &raw)
	if err == nil {
		err = json.Unmarshal(collectionRaw, &page.Collection)
	}
	if err == nil {
		err = json.Unmarshal(raw, &page.Products)
	}
	page.NextCursor = catalogNextCursor(offset, len(page.Products), page.Total, fingerprint)
	return page, missing(err)
}

func (s *Store) CatalogFacets(ctx context.Context) (shop.CatalogFacets, int64, error) {
	var raw []byte
	var revision int64
	var facets shop.CatalogFacets
	err := s.DB.Querier(ctx).QueryRow(ctx, `SELECT revision,jsonb_build_object(
	 'categories',COALESCE((SELECT jsonb_agg(v ORDER BY v) FROM (SELECT DISTINCT data->>'category' v FROM shop_catalog_cards WHERE active AND category<>'' ORDER BY v LIMIT 1000) f),'[]'::jsonb),
	 'brands',COALESCE((SELECT jsonb_agg(v ORDER BY v) FROM (SELECT DISTINCT data->>'brand' v FROM shop_catalog_cards WHERE active AND brand<>'' ORDER BY v LIMIT 1000) f),'[]'::jsonb),
	 'tags',COALESCE((SELECT jsonb_agg(v ORDER BY v) FROM (SELECT DISTINCT unnest(tags) v FROM shop_catalog_cards WHERE active ORDER BY v LIMIT 1000) f),'[]'::jsonb),
	 'sizes',COALESCE((SELECT jsonb_agg(v ORDER BY v) FROM (SELECT DISTINCT variant->>'size' v FROM shop_catalog_cards CROSS JOIN LATERAL jsonb_array_elements(data->'variants') variant WHERE active AND COALESCE(variant->>'size','')<>'' ORDER BY v LIMIT 1000) f),'[]'::jsonb),
	 'colors',COALESCE((SELECT jsonb_agg(v ORDER BY v) FROM (SELECT DISTINCT COALESCE(NULLIF(btrim(variant->>'colorName'),''),NULLIF(btrim(variant->>'color'),'')) v FROM shop_catalog_cards CROSS JOIN LATERAL jsonb_array_elements(data->'variants') variant WHERE active ORDER BY v LIMIT 1000) f WHERE v IS NOT NULL),'[]'::jsonb))
	 FROM shop_catalog_state WHERE id=true`).Scan(&revision, &raw)
	if err == nil {
		err = json.Unmarshal(raw, &facets)
	}
	return facets, revision, missing(err)
}

func (s *Store) ValidateCollectionProducts(ctx context.Context, ids []string) error {
	if len(ids) > 500 {
		return shop.ErrInvalid
	}
	var found int
	err := s.DB.Querier(ctx).QueryRow(ctx, `SELECT count(*) FROM shop_products WHERE id=ANY($1::text[])`, ids).Scan(&found)
	if err != nil {
		return err
	}
	if found != len(ids) {
		return shop.ErrInvalid
	}
	return nil
}

// PreviewCollection uses the same normalized matcher as persisted membership;
// seller input is represented as a composite row, never interpolated SQL.
func (s *Store) PreviewCollection(ctx context.Context, c shop.Collection, limit int) (shop.CollectionPage, error) {
	if err := c.ValidateRule(); err != nil {
		return shop.CollectionPage{}, err
	}
	c = c.Normalized()
	if limit < 1 || limit > 100 {
		limit = 12
	}
	var raw []byte
	page := shop.CollectionPage{Collection: c, Products: []shop.ProductCard{}}
	statement := `WITH rule AS (SELECT jsonb_populate_record(NULL::shop_catalog_collections,
	 jsonb_build_object('mode',$1::text,'match',$2::text,'categories',to_jsonb($3::text[]),'tags',to_jsonb($4::text[]),'product_ids',to_jsonb($5::text[]))) c)
	 SELECT state.revision,(SELECT count(*) FROM shop_catalog_cards card,rule WHERE shop_catalog_matches(rule.c,card)),
	 COALESCE((SELECT jsonb_agg(p.data ORDER BY p.ordinal) FROM (
	 SELECT card.data,row_number() OVER(ORDER BY CASE WHEN $1='manual' THEN array_position($5::text[],card.product_id) ELSE 0 END,card.created_at DESC,card.product_id) ordinal
	 FROM shop_catalog_cards card,rule WHERE shop_catalog_matches(rule.c,card)
	 ORDER BY CASE WHEN $1='manual' THEN array_position($5::text[],card.product_id) ELSE 0 END,card.created_at DESC,card.product_id LIMIT $6) p),'[]'::jsonb)
	 FROM shop_catalog_state state WHERE state.id=true`
	err := s.DB.Querier(ctx).QueryRow(ctx, statement, c.Mode, c.Rule.Match, c.Rule.Categories, c.Rule.Tags, c.ProductIDs, limit).Scan(&page.Revision, &page.Total, &raw)
	if err == nil {
		err = json.Unmarshal(raw, &page.Products)
	}
	return page, missing(err)
}

func (s *Store) ClaimCatalogEvent(ctx context.Context) (shop.CatalogEvent, error) {
	var event shop.CatalogEvent
	lease := uuid.NewString()
	err := s.DB.Querier(ctx).QueryRow(ctx, `UPDATE shop_catalog_outbox SET lease=$1,leased_until=clock_timestamp()+interval '30 seconds'
	 WHERE id=(SELECT id FROM shop_catalog_outbox WHERE available_at<=clock_timestamp() AND leased_until<=clock_timestamp() FOR UPDATE SKIP LOCKED LIMIT 1)
	 RETURNING generation,lease`, lease).Scan(&event.Revision, &event.Lease)
	return event, missing(err)
}

func (s *Store) CompleteCatalogEvent(ctx context.Context, event shop.CatalogEvent) error {
	// A newer generation committed during dispatch must remain pending. A stale
	// worker cannot delete another worker's leased generation.
	_, err := s.DB.Querier(ctx).Exec(ctx, `WITH completed AS (
	 DELETE FROM shop_catalog_outbox WHERE id=true AND generation=$1 AND lease=$2 RETURNING id)
	 UPDATE shop_catalog_outbox SET lease='',leased_until='-infinity',available_at=clock_timestamp()
	 WHERE id=true AND generation<>$1 AND lease=$2`, event.Revision, event.Lease)
	return err
}

func (s *Store) RetryCatalogEvent(ctx context.Context, event shop.CatalogEvent, delay time.Duration) error {
	seconds := min(max(delay.Seconds(), 0), 300)
	_, err := s.DB.Querier(ctx).Exec(ctx, `UPDATE shop_catalog_outbox SET lease='',leased_until='-infinity',available_at=clock_timestamp()+$3*interval '1 second' WHERE id=true AND lease=$2 AND generation >= $1`, event.Revision, event.Lease, seconds)
	return err
}

// RefreshCatalogPopularity expires old sales buckets once per calendar day.
// The worker calls it on startup and day changes, never on catalog requests.
func (s *Store) RefreshCatalogPopularity(ctx context.Context) error {
	_, err := s.DB.Querier(ctx).Exec(ctx, "SELECT shop_catalog_refresh_popularity()")
	return err
}
