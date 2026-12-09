//go:build integration

package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	kitpg "github.com/PouryDev/server-infrastructure/gokit/postgres"
	"github.com/PouryDev/storefront/internal/adapter/store"
	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/PouryDev/storefront/internal/usecase/commerce"
	"github.com/PouryDev/storefront/migrations"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestManagedTaxonomyMigrationNullableBrandAndRename(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db, err := kitpg.Connect(ctx, kitpg.Config{URL: os.Getenv("DATABASE_URL"), MaxConns: 2, PreparedStatements: true})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rollback := errors.New("rollback taxonomy integration fixtures")
	err = db.WithTx(ctx, func(ctx context.Context) error {
		schema := "storefront_taxonomy_" + strings.ReplaceAll(uuid.NewString(), "-", "")
		if _, err := db.Querier(ctx).Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize()); err != nil {
			return err
		}
		if _, err := db.Querier(ctx).Exec(ctx, "SET LOCAL search_path TO "+pgx.Identifier{schema}.Sanitize()); err != nil {
			return err
		}
		r := &store.Store{DB: db, Secret: []byte(strings.Repeat("t", 32))}
		files, err := fs.Glob(migrations.FS, "*.sql")
		if err != nil {
			return err
		}
		for _, file := range files {
			if file == "20261123000004_taxonomy.sql" {
				settings := shop.Settings{Revision: 1, Name: "Taxonomy", Modules: map[string]bool{"collections": true}, Collections: []shop.Collection{{ID: "auto", Slug: "auto", Name: "خودکار", Mode: "automatic", Rule: shop.CollectionRule{Categories: []string{"پوشاک"}, Match: "all"}, Active: true}}}
				if err := r.SaveSettings(ctx, settings); err != nil {
					return err
				}
				for _, p := range []shop.Product{{ID: "branded", Slug: "branded", Name: "Branded", Category: "پوشاک", Brand: "برند قدیمی", Active: true, Variants: []shop.Variant{{ID: "branded-v", Price: 10000, Stock: 3}}}, {ID: "unbranded", Slug: "unbranded", Name: "Unbranded", Category: "پوشاک", Active: true, Variants: []shop.Variant{{ID: "unbranded-v", Price: 10000, Stock: 3}}}} {
					if err := r.SaveProduct(ctx, p); err != nil {
						return err
					}
				}
			}
			body, err := migrations.FS.ReadFile(file)
			if err != nil {
				return err
			}
			if _, err := db.Querier(ctx).Exec(ctx, strings.Split(string(body), "-- +goose Down")[0], pgx.QueryExecModeSimpleProtocol); err != nil {
				return fmt.Errorf("%s: %w", file, err)
			}
		}
		app := commerce.New(r, nil, "http://test.localhost")
		u := shop.User{ID: "seller", Role: "seller"}
		categories, err := r.Categories(ctx)
		if err != nil {
			return err
		}
		brands, err := r.Brands(ctx)
		if err != nil {
			return err
		}
		if len(categories) != 1 || len(brands) != 1 || categories[0].ProductCount != 2 || brands[0].ProductCount != 1 {
			return errors.New("legacy taxonomy backfill/count failed")
		}
		originalCategory := categories[0]
		branded, err := r.Product(ctx, "branded")
		if err != nil {
			return err
		}
		unbranded, err := r.Product(ctx, "unbranded")
		if err != nil {
			return err
		}
		if branded.CategoryID != originalCategory.ID || branded.BrandID == nil || unbranded.BrandID != nil {
			return errors.New("managed IDs or nullable brand not backfilled")
		}
		var nullBrand bool
		if err := db.Querier(ctx).QueryRow(ctx, "SELECT brand_id IS NULL AND data->'brandId'='null'::jsonb FROM shop_products WHERE id='unbranded'").Scan(&nullBrand); err != nil || !nullBrand {
			return errors.New("brand is not SQL/JSON nullable")
		}
		body, _ := json.Marshal(branded)
		var explicit map[string]any
		if err := json.Unmarshal(body, &explicit); err != nil {
			return err
		}
		explicit["brandId"] = nil // A stale display label must not reinstate a removed brand.
		body, _ = json.Marshal(explicit)
		if err := json.Unmarshal(body, &branded); err != nil {
			return err
		}
		if err := app.SaveProduct(ctx, u, branded); err != nil {
			return err
		}
		branded, err = r.Product(ctx, "branded")
		if err != nil {
			return err
		}
		if branded.BrandID != nil || branded.Brand != "" {
			return errors.New("explicit null did not remove brand")
		}
		originalCategory.Name = "پوشاک تازه"
		renamed, err := app.SaveCategory(ctx, u, originalCategory)
		if err != nil {
			return err
		}
		branded, err = r.Product(ctx, "branded")
		if err != nil {
			return err
		}
		settings, err := r.Settings(ctx, false)
		if err != nil {
			return err
		}
		page, err := r.CatalogCollectionPage(ctx, "auto", shop.CatalogQuery{})
		if err != nil {
			return err
		}
		if branded.CategoryID != originalCategory.ID || branded.Category != "پوشاک تازه" || settings.Revision != 2 || !slices.Contains(settings.Collections[0].Rule.Categories, "پوشاک تازه") || page.Total != 2 {
			return errors.New("category rename detached products or automatic collection")
		}
		if err := app.DeleteTaxonomy(ctx, u, "category", renamed.ID, renamed.Revision); !errors.Is(err, shop.ErrConflict) {
			return errors.New("in-use category deletion accepted")
		}
		if _, err := app.SaveCategory(ctx, u, originalCategory); !errors.Is(err, shop.ErrConflict) {
			return errors.New("stale category revision accepted")
		}
		parent, err := app.SaveCategory(ctx, u, shop.Category{Name: "والد جدید", Slug: "new-parent", Active: true})
		if err != nil {
			return err
		}
		child, err := app.SaveCategory(ctx, u, shop.Category{Name: "فرزند جدید", Slug: "new-child", ParentID: &parent.ID, Active: true})
		if err != nil {
			return err
		}
		hierarchyProduct := shop.Product{ID: "child-product", Slug: "child-product", Name: "محصول زیردسته", CategoryID: child.ID, Active: true, Variants: []shop.Variant{{ID: "child-product-v", Price: 10000, Stock: 3}}}
		if err := app.SaveProduct(ctx, u, hierarchyProduct); err != nil {
			return err
		}
		assertParent := func(name string, total int) error {
			page, err := r.CatalogProductsPage(ctx, shop.CatalogQuery{Category: name, Limit: 24})
			if err != nil || page.Total != total {
				return fmt.Errorf("parent category %s should include %d descendant products: %+v %w", name, total, page, err)
			}
			return nil
		}
		if err := assertParent(parent.Name, 1); err != nil {
			return err
		}
		public, _, err := r.CatalogTaxonomy(ctx)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(public.Categories, func(c shop.Category) bool { return c.ID == parent.ID && c.ProductCount == 1 }) {
			return errors.New("parent public count excluded descendant product")
		}
		settings, err = r.Settings(ctx, false)
		if err != nil {
			return err
		}
		parentCollection, _, err := app.SaveCollection(ctx, u, settings.Revision, shop.Collection{Slug: "parent-auto", Name: "کالکشن والد", Mode: "automatic", Rule: shop.CollectionRule{Categories: []string{parent.Name}, Match: "all"}, Active: true})
		if err != nil {
			return err
		}
		parentPage, err := r.CatalogCollectionPage(ctx, "parent-auto", shop.CatalogQuery{})
		if err != nil || parentPage.Total != 1 {
			return errors.New("parent automatic rule excluded descendant product")
		}
		if err := r.Reserve(ctx, "child-product-v", 3); err != nil {
			return err
		}
		parentPage, err = r.CatalogCollectionPage(ctx, "parent-auto", shop.CatalogQuery{})
		if err != nil || parentPage.Total != 0 {
			return errors.New("parent automatic rule retained sold-out descendant")
		}
		if err := r.Release(ctx, "child-product-v", 3); err != nil {
			return err
		}
		parent.Active = false
		parent, err = app.SaveCategory(ctx, u, parent)
		if err != nil {
			return err
		}
		public, _, err = r.CatalogTaxonomy(ctx)
		if err != nil || slices.ContainsFunc(public.Categories, func(c shop.Category) bool { return c.ID == parent.ID || c.ID == child.ID }) {
			return errors.New("archived parent leaked active child in public navigation")
		}
		parent.Active = true
		parent.Name = "والد ویرایش‌شده"
		parent, err = app.SaveCategory(ctx, u, parent)
		if err != nil {
			return err
		}
		if err := assertParent(parent.Name, 1); err != nil {
			return err
		}
		parentPage, err = r.CatalogCollectionPage(ctx, "parent-auto", shop.CatalogQuery{})
		hierarchyProduct, productErr := r.Product(ctx, "child-product")
		if err != nil || productErr != nil || parentPage.Total != 1 || !slices.Contains(hierarchyProduct.CategoryPath, parent.Name) {
			return errors.New("parent rename lost descendant path or automatic rule")
		}
		secondRoot, err := app.SaveCategory(ctx, u, shop.Category{Name: "ریشه دیگر", Slug: "another-root", Active: true})
		if err != nil {
			return err
		}
		parent.ParentID = &secondRoot.ID
		parent, err = app.SaveCategory(ctx, u, parent)
		if err != nil {
			return err
		}
		if err := assertParent(secondRoot.Name, 1); err != nil {
			return err
		}
		parent.ParentID = nil
		parent, err = app.SaveCategory(ctx, u, parent)
		if err != nil {
			return err
		}
		if err := assertParent(secondRoot.Name, 0); err != nil {
			return err
		}
		if err := app.DeleteTaxonomy(ctx, u, "category", secondRoot.ID, secondRoot.Revision); err != nil {
			return err
		}
		parent.ParentID = &child.ID
		if _, err := app.SaveCategory(ctx, u, parent); !errors.Is(err, shop.ErrInvalid) {
			return errors.New("category parent cycle accepted")
		}
		if err := app.DeleteTaxonomy(ctx, u, "category", parent.ID, parent.Revision); !errors.Is(err, shop.ErrConflict) {
			return errors.New("parent with child deletion accepted")
		}
		hierarchyProduct.Active, hierarchyProduct.Category, hierarchyProduct.CategoryID = false, "", ""
		if err := app.SaveProduct(ctx, u, hierarchyProduct); err != nil {
			return err
		}
		settings, err = r.Settings(ctx, false)
		if err != nil {
			return err
		}
		if _, err := app.DeleteCollection(ctx, u, settings.Revision, parentCollection.ID); err != nil {
			return err
		}
		if err := app.DeleteTaxonomy(ctx, u, "category", child.ID, child.Revision); err != nil {
			return err
		}
		if err := app.DeleteTaxonomy(ctx, u, "category", parent.ID, parent.Revision); err != nil {
			return err
		}
		brand, err := app.SaveBrand(ctx, u, shop.Brand{Name: "برند تازه", Slug: "new-brand", Active: true})
		if err != nil {
			return err
		}
		unbranded.BrandID = &brand.ID
		if err := app.SaveProduct(ctx, u, unbranded); err != nil {
			return err
		}
		if err := app.DeleteTaxonomy(ctx, u, "brand", brand.ID, brand.Revision); !errors.Is(err, shop.ErrConflict) {
			return errors.New("in-use brand deletion accepted")
		}
		brand.Name = "برند ویرایش‌شده"
		brand, err = app.SaveBrand(ctx, u, brand)
		if err != nil {
			return err
		}
		unbranded, err = r.Product(ctx, "unbranded")
		if err != nil {
			return err
		}
		if unbranded.Brand != brand.Name || unbranded.BrandID == nil || *unbranded.BrandID != brand.ID {
			return errors.New("brand rename lost linked product")
		}
		unbranded.BrandID = nil
		unbranded.BrandIDExplicit = true
		if err := app.SaveProduct(ctx, u, unbranded); err != nil {
			return err
		}
		if err := app.DeleteTaxonomy(ctx, u, "brand", brand.ID, brand.Revision); err != nil {
			return err
		}
		renamed.Active = false
		renamed, err = app.SaveCategory(ctx, u, renamed)
		if err != nil {
			return err
		}
		public, revision, err := r.CatalogTaxonomy(ctx)
		if err != nil {
			return err
		}
		if len(public.Categories) != 0 || public.Revision != revision {
			return errors.New("inactive category leaked public snapshot")
		}
		renamed.Active = true
		if _, err := app.SaveCategory(ctx, u, renamed); err != nil {
			return err
		}
		public, _, err = r.CatalogTaxonomy(ctx)
		if err != nil {
			return err
		}
		if len(public.Categories) != 1 || public.Categories[0].ProductCount != 2 || public.Categories[0].Name != "پوشاک تازه" {
			return errors.New("public taxonomy/count not restored")
		}
		if _, err := app.Categories(ctx, shop.User{ID: "customer", Role: "customer"}); !errors.Is(err, shop.ErrForbidden) {
			return errors.New("customer accessed taxonomy management")
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}
