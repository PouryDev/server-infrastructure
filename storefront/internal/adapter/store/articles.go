package store

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/PouryDev/storefront/internal/domain/shop"
	"time"
)

const publishedArticleSQL = `data->>'published'='true' AND (data->>'publishedAt')::timestamptz<=now()`

func (s *Store) Articles(ctx context.Context) ([]shop.Article, error) {
	return list[shop.Article](ctx, s, `SELECT data-'sections'-'links' FROM shop_articles WHERE `+publishedArticleSQL+` ORDER BY data->>'publishedAt' DESC,id LIMIT 1000`)
}
func (s *Store) Article(ctx context.Context, slug string) (shop.Article, error) {
	return read[shop.Article](ctx, s, `SELECT data FROM shop_articles WHERE slug=$1 AND `+publishedArticleSQL, slug)
}
func (s *Store) SEOCounts(ctx context.Context) (shop.SEOCounts, error) {
	var n shop.SEOCounts
	err := s.DB.Querier(ctx).QueryRow(ctx, `SELECT (SELECT count(*) FROM shop_products WHERE data->>'active'='true'),(SELECT count(*) FROM shop_articles WHERE `+publishedArticleSQL+`)`).Scan(&n.Products, &n.Articles)
	return n, err
}
func (s *Store) SEOItems(ctx context.Context, kind string, offset, limit int) ([]shop.SEOItem, error) {
	table, where := "shop_products", "data->>'active'='true'"
	if kind == "articles" {
		table, where = "shop_articles", publishedArticleSQL
	} else if kind != "products" {
		return nil, shop.ErrInvalid
	}
	rows, err := s.DB.Querier(ctx).Query(ctx, fmt.Sprintf(`SELECT slug,COALESCE(data->>'image',''),COALESCE(data->>'modifiedAt',data->>'updatedAt',data->>'createdAt','') FROM %s WHERE %s ORDER BY id LIMIT $1 OFFSET $2`, table, where), limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []shop.SEOItem{}
	for rows.Next() {
		var item shop.SEOItem
		var modified string
		if err = rows.Scan(&item.Slug, &item.Image, &modified); err != nil {
			return nil, err
		}
		item.ModifiedAt, _ = time.Parse(time.RFC3339Nano, modified)
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) SaveArticle(ctx context.Context, a shop.Article) error {
	if err := a.Validate(); err != nil {
		return err
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return err
	}
	_, err = s.DB.Querier(ctx).Exec(ctx, `INSERT INTO shop_articles(id,slug,data) VALUES($1,$2,$3) ON CONFLICT(id) DO UPDATE SET slug=EXCLUDED.slug,data=EXCLUDED.data`, a.ID, a.Slug, raw)
	return err
}
