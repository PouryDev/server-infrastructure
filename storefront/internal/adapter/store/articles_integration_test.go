//go:build integration

package store_test

import (
	"context"
	"errors"
	kitpg "github.com/PouryDev/server-infrastructure/gokit/postgres"
	"github.com/PouryDev/storefront/internal/adapter/store"
	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/PouryDev/storefront/migrations"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"io/fs"
	"os"
	"strings"
	"testing"
	"time"
)

func TestEditorialVisibilityAndSitemapPaginationRealPostgres(t *testing.T) {
	db, err := kitpg.Connect(t.Context(), kitpg.Config{URL: os.Getenv("DATABASE_URL"), MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rollback := errors.New("rollback editorial fixtures")
	err = db.WithTx(t.Context(), func(ctx context.Context) error {
		q := db.Querier(ctx)
		schema := "editorial_it_" + strings.ReplaceAll(uuid.NewString(), "-", "")
		if _, err := q.Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize()); err != nil {
			return err
		}
		if _, err := q.Exec(ctx, "SET LOCAL search_path TO "+pgx.Identifier{schema}.Sanitize()); err != nil {
			return err
		}
		files, err := fs.Glob(migrations.FS, "*.sql")
		if err != nil {
			return err
		}
		for _, file := range files {
			body, err := migrations.FS.ReadFile(file)
			if err != nil {
				return err
			}
			if _, err = q.Exec(ctx, strings.Split(string(body), "-- +goose Down")[0], pgx.QueryExecModeSimpleProtocol); err != nil {
				return err
			}
		}
		if _, err := q.Exec(ctx, `INSERT INTO shop_products(id,slug,data) VALUES('p1','one','{"name":"One","active":true,"image":"/media/one","variants":[]}'),('p2','hidden','{"name":"Hidden","active":false,"variants":[]}'),('p3','three','{"name":"Three","active":true,"variants":[]}')`); err != nil {
			return err
		}

		repo := &store.Store{DB: db}
		now := time.Now().Add(-time.Hour)
		article := shop.Article{ID: "a1", Slug: "published-guide", Title: "راهنما", Published: true, PublishedAt: now, ModifiedAt: now, Sections: []shop.ArticleSection{{Heading: "انتخاب", Paragraphs: []string{"متن مقاله"}}}}
		for _, kind := range []string{"published", "draft", "future"} {
			a := article
			a.ID = kind
			a.Slug = kind
			if kind == "draft" {
				a.Published = false
			}
			if kind == "future" {
				a.PublishedAt = time.Now().Add(time.Hour)
				a.ModifiedAt = a.PublishedAt
			}
			if err := repo.SaveArticle(ctx, a); err != nil {
				return err
			}
		}
		items, err := repo.Articles(ctx)
		if err != nil {
			return err
		}
		if len(items) != 1 || items[0].Slug != "published" || len(items[0].Sections) != 0 {
			t.Fatal(items)
		}
		for _, slug := range []string{"draft", "future"} {
			if _, err = repo.Article(ctx, slug); !errors.Is(err, shop.ErrNotFound) {
				t.Fatal(slug, err)
			}
		}
		a, err := repo.Article(ctx, "published")
		if err != nil || len(a.Sections) != 1 {
			t.Fatal(a, err)
		}
		counts, err := repo.SEOCounts(ctx)
		if err != nil {
			return err
		}
		if counts.Products != 2 || counts.Articles != 1 {
			t.Fatal(counts)
		}
		entries, err := repo.SEOItems(ctx, "products", 1, 1)
		if err != nil {
			return err
		}
		if len(entries) != 1 || entries[0].Slug != "three" {
			t.Fatal(entries)
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}
