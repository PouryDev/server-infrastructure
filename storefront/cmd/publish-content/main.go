// Command publish-content applies a reviewed merchant content bundle without touching commerce data.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	kitpg "github.com/PouryDev/server-infrastructure/gokit/postgres"
	"github.com/PouryDev/storefront/internal/adapter/store"
	"github.com/PouryDev/storefront/internal/domain/shop"
	"io"
	"os"
	"time"
)

type bundle struct {
	StoreName    string                      `json:"storeName"`
	Articles     []shop.Article              `json:"articles"`
	Pages        map[string]shop.ContentPage `json:"contentPages"`
	SocialLinks  []shop.ContentLink          `json:"socialLinks"`
	EnamadHTML   string                      `json:"enamadHtml"`
	ReturnPolicy shop.ReturnPolicy           `json:"returnPolicy"`
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	var b bundle
	decoder := json.NewDecoder(io.LimitReader(os.Stdin, 2<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&b); err != nil {
		return err
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		return errors.New("invalid trailing content")
	}
	if b.StoreName == "" {
		return errors.New("storeName is required")
	}
	for _, a := range b.Articles {
		if err := a.Validate(); err != nil {
			return fmt.Errorf("article %s: %w", a.Slug, err)
		}
	}
	badge, err := shop.SanitizeEnamad(b.EnamadHTML)
	if err != nil {
		return err
	}
	patch := shop.Settings{ContentPages: b.Pages, SocialLinks: b.SocialLinks, EnamadHTML: badge, ReturnPolicy: b.ReturnPolicy}
	if err = patch.Validate(); err != nil {
		return err
	}
	values := map[string]any{"contentPages": b.Pages, "returnPolicy": b.ReturnPolicy}
	if b.SocialLinks != nil {
		values["socialLinks"] = b.SocialLinks
	}
	if badge != "" {
		values["enamadHtml"] = badge
	}
	raw, err := json.Marshal(values)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := kitpg.Connect(ctx, kitpg.Config{URL: os.Getenv("DATABASE_URL"), MaxConns: 2})
	if err != nil {
		return err
	}
	defer db.Close()
	repo := &store.Store{DB: db}
	err = db.WithTx(ctx, func(ctx context.Context) error {
		q := db.Querier(ctx)
		var name string
		if err := q.QueryRow(ctx, "SELECT data->>'name' FROM shop_settings WHERE id=true FOR UPDATE").Scan(&name); err != nil {
			return err
		}
		if name != b.StoreName {
			return errors.New("content bundle belongs to another store; no data was changed")
		}
		for _, a := range b.Articles {
			if err := repo.SaveArticle(ctx, a); err != nil {
				return err
			}
		}
		_, err := q.Exec(ctx, `UPDATE shop_settings SET data=data||$1::jsonb||jsonb_build_object('contentPages',COALESCE(data->'contentPages','{}'::jsonb)||COALESCE($1::jsonb->'contentPages','{}'::jsonb),'revision',COALESCE((data->>'revision')::int,0)+1) WHERE id=true`, raw)
		return err
	})
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"status": "published", "articles": len(b.Articles), "pages": len(b.Pages)})
}
