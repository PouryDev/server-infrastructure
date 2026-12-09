package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/jackc/pgx/v5/pgconn"
)

const categoryJSON = `jsonb_build_object('id',c.id,'name',c.name,'slug',c.slug,'parentId',c.parent_id,'image',c.image,'description',c.description,'active',c.active,'position',c.position,'revision',c.revision)`
const brandJSON = `jsonb_build_object('id',b.id,'name',b.name,'slug',b.slug,'logo',b.logo,'description',b.description,'active',b.active,'position',b.position,'revision',b.revision)`

func (s *Store) Categories(ctx context.Context) ([]shop.Category, error) {
	return list[shop.Category](ctx, s, `WITH counts AS (SELECT path.label,count(*) n FROM shop_catalog_cards card CROSS JOIN LATERAL unnest(card.category_path) path(label) GROUP BY path.label)
	 SELECT `+categoryJSON+`||jsonb_build_object('productCount',COALESCE(counts.n,0))
	 FROM shop_categories c LEFT JOIN counts ON counts.label=c.normalized_name ORDER BY c.position,c.name,c.id LIMIT 1000`)
}

func (s *Store) Brands(ctx context.Context) ([]shop.Brand, error) {
	return list[shop.Brand](ctx, s, `WITH counts AS (SELECT brand_id,count(*) n FROM shop_products WHERE brand_id IS NOT NULL GROUP BY brand_id)
	 SELECT `+brandJSON+`||jsonb_build_object('productCount',COALESCE(counts.n,0))
	 FROM shop_brands b LEFT JOIN counts ON counts.brand_id=b.id ORDER BY b.position,b.name,b.id LIMIT 1000`)
}

func taxonomyError(err error) error {
	var e *pgconn.PgError
	if errors.As(err, &e) && e.Code == "23505" {
		return fmt.Errorf("%w: نام یا آدرس انگلیسی تکراری است؛ نام دیگری انتخاب کنید", shop.ErrConflict)
	}
	if errors.As(err, &e) && (e.Code == "23503" || e.Code == "23514") {
		return fmt.Errorf("%w: دسته‌بندی مادر یا اطلاعات برند معتبر نیست", shop.ErrInvalid)
	}
	return missing(err)
}

func (s *Store) SaveCategory(ctx context.Context, c shop.Category) (shop.Category, error) {
	if c.ParentID != nil {
		var valid bool
		err := s.DB.Querier(ctx).QueryRow(ctx, `WITH RECURSIVE parents AS (
		 SELECT id,parent_id FROM shop_categories WHERE id=$1 UNION SELECT c.id,c.parent_id FROM shop_categories c JOIN parents p ON c.id=p.parent_id)
		 SELECT EXISTS(SELECT 1 FROM parents) AND NOT EXISTS(SELECT 1 FROM parents WHERE id=$2)`, *c.ParentID, c.ID).Scan(&valid)
		if err != nil {
			return c, err
		}
		if !valid {
			return c, fmt.Errorf("%w: دسته‌بندی مادر وجود ندارد یا باعث ایجاد چرخه می‌شود", shop.ErrInvalid)
		}
	}
	var revision int
	if c.Revision == 0 {
		var count int
		if err := s.DB.Querier(ctx).QueryRow(ctx, "SELECT count(*) FROM shop_categories").Scan(&count); err != nil {
			return c, err
		}
		if count >= 1000 {
			return c, fmt.Errorf("%w: حداکثر هزار دسته‌بندی قابل تعریف است", shop.ErrInvalid)
		}
		err := s.DB.Querier(ctx).QueryRow(ctx, `INSERT INTO shop_categories(id,name,slug,parent_id,image,description,active,position)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING revision`, c.ID, c.Name, c.Slug, c.ParentID, c.Image, c.Description, c.Active, c.Position).Scan(&revision)
		if err != nil {
			return c, taxonomyError(err)
		}
	} else {
		tag, err := s.DB.Querier(ctx).Exec(ctx, `UPDATE shop_categories SET name=$2,slug=$3,parent_id=$4,image=$5,description=$6,active=$7,position=$8,revision=revision+1 WHERE id=$1 AND revision=$9`, c.ID, c.Name, c.Slug, c.ParentID, c.Image, c.Description, c.Active, c.Position, c.Revision)
		if err != nil {
			return c, taxonomyError(err)
		}
		if tag.RowsAffected() != 1 {
			return c, fmt.Errorf("%w: دسته‌بندی تغییر کرده است؛ صفحه را تازه کنید", shop.ErrConflict)
		}
	}
	return read[shop.Category](ctx, s, `SELECT `+categoryJSON+`||jsonb_build_object('productCount',(SELECT count(*) FROM shop_catalog_cards WHERE category_path @> ARRAY[c.normalized_name]::text[])) FROM shop_categories c WHERE c.id=$1`, c.ID)
}

func (s *Store) SaveBrand(ctx context.Context, b shop.Brand) (shop.Brand, error) {
	if b.Revision == 0 {
		var count int
		if err := s.DB.Querier(ctx).QueryRow(ctx, "SELECT count(*) FROM shop_brands").Scan(&count); err != nil {
			return b, err
		}
		if count >= 1000 {
			return b, fmt.Errorf("%w: حداکثر هزار برند قابل تعریف است", shop.ErrInvalid)
		}
		_, err := s.DB.Querier(ctx).Exec(ctx, `INSERT INTO shop_brands(id,name,slug,logo,description,active,position) VALUES($1,$2,$3,$4,$5,$6,$7)`, b.ID, b.Name, b.Slug, b.Logo, b.Description, b.Active, b.Position)
		if err != nil {
			return b, taxonomyError(err)
		}
	} else {
		tag, err := s.DB.Querier(ctx).Exec(ctx, `UPDATE shop_brands SET name=$2,slug=$3,logo=$4,description=$5,active=$6,position=$7,revision=revision+1 WHERE id=$1 AND revision=$8`, b.ID, b.Name, b.Slug, b.Logo, b.Description, b.Active, b.Position, b.Revision)
		if err != nil {
			return b, taxonomyError(err)
		}
		if tag.RowsAffected() != 1 {
			return b, fmt.Errorf("%w: برند تغییر کرده است؛ صفحه را تازه کنید", shop.ErrConflict)
		}
	}
	return read[shop.Brand](ctx, s, `SELECT `+brandJSON+`||jsonb_build_object('productCount',(SELECT count(*) FROM shop_products WHERE brand_id=b.id)) FROM shop_brands b WHERE b.id=$1`, b.ID)
}

func (s *Store) DeleteCategory(ctx context.Context, id string, revision int) error {
	var current int
	var name string
	if err := s.DB.Querier(ctx).QueryRow(ctx, "SELECT revision,name FROM shop_categories WHERE id=$1 FOR UPDATE", id).Scan(&current, &name); err != nil {
		return missing(err)
	}
	if current != revision {
		return fmt.Errorf("%w: دسته‌بندی تغییر کرده است؛ صفحه را تازه کنید", shop.ErrConflict)
	}
	var inUse bool
	err := s.DB.Querier(ctx).QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM shop_products WHERE category_id=$1)
	 OR EXISTS(SELECT 1 FROM shop_categories WHERE parent_id=$1)
	 OR EXISTS(SELECT 1 FROM shop_catalog_collections WHERE categories @> ARRAY[$2]::text[])
	 OR EXISTS(SELECT 1 FROM shop_campaigns WHERE COALESCE(data->'categories','[]'::jsonb) ? $2)`, id, shop.NormalizeCatalogLabel(name)).Scan(&inUse)
	if err != nil {
		return err
	}
	if inUse {
		return fmt.Errorf("%w: این دسته‌بندی در محصول، زیردسته، کالکشن یا کمپین استفاده شده است؛ آن را غیرفعال کنید یا وابستگی‌ها را جابه‌جا کنید", shop.ErrConflict)
	}
	_, err = s.DB.Querier(ctx).Exec(ctx, "DELETE FROM shop_categories WHERE id=$1", id)
	return taxonomyError(err)
}

func (s *Store) DeleteBrand(ctx context.Context, id string, revision int) error {
	var current int
	if err := s.DB.Querier(ctx).QueryRow(ctx, "SELECT revision FROM shop_brands WHERE id=$1 FOR UPDATE", id).Scan(&current); err != nil {
		return missing(err)
	}
	if current != revision {
		return fmt.Errorf("%w: برند تغییر کرده است؛ صفحه را تازه کنید", shop.ErrConflict)
	}
	var inUse bool
	if err := s.DB.Querier(ctx).QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM shop_products WHERE brand_id=$1)", id).Scan(&inUse); err != nil {
		return err
	}
	if inUse {
		return fmt.Errorf("%w: این برند به محصول متصل است؛ آن را غیرفعال کنید یا برند محصولات را تغییر دهید", shop.ErrConflict)
	}
	_, err := s.DB.Querier(ctx).Exec(ctx, "DELETE FROM shop_brands WHERE id=$1", id)
	return taxonomyError(err)
}

// ResolveProductTaxonomy validates explicit identities while retaining legacy
// label imports. The PostgreSQL trigger canonicalizes both write paths.
func (s *Store) ResolveProductTaxonomy(ctx context.Context, p shop.Product) (shop.Product, error) {
	if p.CategoryID != "" {
		if err := s.DB.Querier(ctx).QueryRow(ctx, "SELECT name FROM shop_categories WHERE id=$1", p.CategoryID).Scan(&p.Category); err != nil {
			if errors.Is(missing(err), shop.ErrNotFound) {
				return p, fmt.Errorf("%w: دسته‌بندی انتخاب‌شده وجود ندارد؛ دوباره انتخاب کنید", shop.ErrInvalid)
			}
			return p, err
		}
	} else {
		p.Category = strings.TrimSpace(p.Category)
	}
	if p.BrandID != nil {
		if err := s.DB.Querier(ctx).QueryRow(ctx, "SELECT name FROM shop_brands WHERE id=$1", *p.BrandID).Scan(&p.Brand); err != nil {
			if errors.Is(missing(err), shop.ErrNotFound) {
				return p, fmt.Errorf("%w: برند انتخاب‌شده وجود ندارد؛ دوباره انتخاب کنید", shop.ErrInvalid)
			}
			return p, err
		}
	} else if p.BrandIDExplicit {
		p.Brand = ""
	} else {
		p.Brand = strings.TrimSpace(p.Brand)
	}
	return p, nil
}
