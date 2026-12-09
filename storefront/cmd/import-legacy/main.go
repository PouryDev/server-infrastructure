// Command import-legacy loads a prepared snapshot into a fresh localhost store.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"os"
	"regexp"
	"strings"
	"time"

	kitpg "github.com/PouryDev/server-infrastructure/gokit/postgres"
	"github.com/PouryDev/storefront/internal/adapter/store"
	"github.com/PouryDev/storefront/internal/domain/shop"
)

type importedUser struct {
	ID, Phone, Name, Role, PasswordHash string
	Aliases                             []string
	CreatedAt                           time.Time
}
type importedAddress struct {
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	UserID    string
	shop.SavedAddress
}
type document struct {
	Source             string
	Users              []importedUser
	Categories         []shop.Category
	Products           []shop.Product
	Campaigns          []shop.Discount
	Media              []shop.Upload
	Addresses          []importedAddress
	Orders             []shop.Order
	Settings           shop.Settings
	Raw                map[string][]json.RawMessage
	Redirects          []struct{ Old, ID string }
	HistoricalVariants []struct {
		ProductID string `json:"productId"`
		shop.Variant
	}
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	instance, prefix, err := localImportTarget(os.Getenv("STORE_ORIGIN"), os.Getenv("STORE_INSTANCE"))
	if err != nil {
		return err
	}
	schema := os.Getenv("STORE_IMPORT_SCHEMA")
	if schema != "" && !regexp.MustCompile(`^`+prefix+`_rehearsal_[0-9]{8}_[0-9]{6}$`).MatchString(schema) {
		return errors.New("invalid isolated rehearsal schema")
	}
	var doc document
	if err := json.NewDecoder(os.Stdin).Decode(&doc); err != nil {
		return err
	}
	if doc.Source != instance || len(doc.Users) == 0 || len(doc.Products) == 0 {
		return errors.New("empty or unexpected snapshot")
	}
	if err := doc.Settings.Validate(); err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	for _, p := range doc.Products {
		if err := p.Validate(); err != nil {
			return fmt.Errorf("product %s: %w", p.ID, err)
		}
	}
	for _, c := range doc.Categories {
		if err := c.Validate(); err != nil {
			return fmt.Errorf("category %s: %w", c.ID, err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	db, err := kitpg.Connect(ctx, kitpg.Config{URL: os.Getenv("DATABASE_URL"), MaxConns: 2})
	if err != nil {
		return err
	}
	defer db.Close()
	repo := &store.Store{DB: db, Secret: []byte(os.Getenv("STORE_SECRET"))}
	err = repo.Atomic(ctx, func(ctx context.Context) error {
		q := db.Querier(ctx)
		if schema != "" {
			var exists bool
			if err := q.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM pg_namespace WHERE nspname=$1)", schema).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				return errors.New("rehearsal schema does not exist")
			}
			if _, err := q.Exec(ctx, "SET LOCAL search_path TO "+pgx.Identifier{schema}.Sanitize()); err != nil {
				return err
			}
		}
		var occupied bool
		if err := q.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM shop_products) OR EXISTS(SELECT 1 FROM shop_orders) OR EXISTS(SELECT 1 FROM shop_legacy_records)").Scan(&occupied); err != nil {
			return err
		}
		if occupied {
			return errors.New("destination is not empty; refusing to overwrite existing store data")
		}
		if _, err := q.Exec(ctx, "DELETE FROM shop_sessions"); err != nil {
			return err
		}
		if _, err := q.Exec(ctx, "DELETE FROM shop_users"); err != nil {
			return err
		}
		for _, u := range doc.Users {
			phone, err := shop.Phone(u.Phone)
			if err != nil {
				return fmt.Errorf("user %s has invalid canonical phone", u.ID)
			}
			if !strings.HasPrefix(u.PasswordHash, "$2y$") && !strings.HasPrefix(u.PasswordHash, "$argon2id$") {
				return errors.New("unexpected source password format")
			}
			if _, err = q.Exec(ctx, "INSERT INTO shop_users(id,phone,name,role,password_hash,created_at) VALUES($1,$2,$3,$4,$5,$6)", u.ID, phone, u.Name, u.Role, u.PasswordHash, u.CreatedAt); err != nil {
				return fmt.Errorf("insert user %s: %w", u.ID, err)
			}
			for _, alias := range u.Aliases {
				if alias != "" {
					if _, err = q.Exec(ctx, "INSERT INTO shop_login_aliases(alias,user_id) VALUES($1,$2)", strings.ToLower(strings.TrimSpace(alias)), u.ID); err != nil {
						return fmt.Errorf("user %s alias conflict", u.ID)
					}
				}
			}
		}
		for _, m := range doc.Media {
			if err := repo.SaveMedia(ctx, m); err != nil {
				return err
			}
		}
		for _, c := range doc.Categories {
			if _, err := repo.SaveCategory(ctx, c); err != nil {
				return fmt.Errorf("category %s: %w", c.ID, err)
			}
		}
		for _, p := range doc.Products {
			if err := repo.SaveProduct(ctx, p); err != nil {
				return fmt.Errorf("product %s: %w", p.ID, err)
			}
			if _, err := q.Exec(ctx, "UPDATE shop_products SET created_at=$2,updated_at=$3 WHERE id=$1", p.ID, p.CreatedAt, p.UpdatedAt); err != nil {
				return err
			}
		}
		for _, redirect := range doc.Redirects {
			if _, err := q.Exec(ctx, "INSERT INTO shop_redirects(kind,old_slug,target_id) VALUES('product',$1,$2)", redirect.Old, redirect.ID); err != nil {
				return err
			}
		}
		for _, v := range doc.HistoricalVariants {
			if _, err := q.Exec(ctx, "INSERT INTO shop_variants(id,product_id,price,stock) VALUES($1,$2,$3,$4) ON CONFLICT(id) DO NOTHING", v.ID, v.ProductID, v.Price, v.Stock); err != nil {
				return err
			}
		}
		for _, d := range doc.Campaigns {
			if err := repo.SaveCampaign(ctx, d); err != nil {
				return fmt.Errorf("campaign %s: %w", d.ID, err)
			}
		}
		for _, a := range doc.Addresses {
			if err := repo.SaveAddress(ctx, a.UserID, a.SavedAddress); err != nil {
				return err
			}
			if !a.CreatedAt.IsZero() {
				if _, err := q.Exec(ctx, "UPDATE shop_address_book SET created_at=$2,updated_at=$3 WHERE id=$1", a.ID, a.CreatedAt, a.UpdatedAt); err != nil {
					return err
				}
			}
		}
		for _, o := range doc.Orders {
			// Historical unpaid orders never enter the stock-reservation expiry worker.
			o.Key = "legacy:" + o.ID
			if err := repo.SaveOrder(ctx, o); err != nil {
				return fmt.Errorf("order %s: %w", o.ID, err)
			}
		}
		if err := repo.SaveSettings(ctx, doc.Settings); err != nil {
			return err
		}
		for kind, rows := range doc.Raw {
			for _, raw := range rows {
				var item struct {
					ID json.Number `json:"id"`
				}
				if err := json.Unmarshal(raw, &item); err != nil {
					return err
				}
				if _, err := q.Exec(ctx, "INSERT INTO shop_legacy_records(source,kind,id,data) VALUES($1,$2,$3,$4)", doc.Source, kind, item.ID.String(), []byte(raw)); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]int{"users": len(doc.Users), "products": len(doc.Products), "orders": len(doc.Orders), "addresses": len(doc.Addresses), "media": len(doc.Media), "campaigns": len(doc.Campaigns)})
}

func localImportTarget(origin, instance string) (string, string, error) {
	prefix := map[string]string{"iliywstore": "iliyw", "jemehshop": "jemeh"}[instance]
	if prefix == "" || origin != "http://"+instance+".localhost" {
		return "", "", errors.New("import is restricted to the isolated iliywstore.localhost or jemehshop.localhost instances")
	}
	return instance, prefix, nil
}
