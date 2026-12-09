package web

import (
	"crypto/subtle"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/PouryDev/storefront/internal/usecase/commerce"
)

func (s *Server) admin(fn func(http.ResponseWriter, *http.Request, shop.User)) http.HandlerFunc {
	return s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		if u.Role != "admin" {
			failure(w, shop.ErrForbidden)
			return
		}
		fn(w, r, u)
	}, true)
}

func (s *Server) storefrontRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/account/orders", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		if page == 0 {
			page = 1
		}
		orders, err := s.App.CustomerOrderPageFiltered(r.Context(), u, page, r.URL.Query().Get("status"))
		if err != nil {
			failure(w, err)
			return
		}
		more := len(orders) > 25
		if more {
			orders = orders[:25]
		}
		if orders == nil {
			orders = []shop.Order{}
		}
		jsonOut(w, http.StatusOK, map[string]any{"orders": orders, "page": page, "hasMore": more})
	}, false))
	m.HandleFunc("GET /api/account/summary", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		out, err := s.App.CustomerSummary(r.Context(), u)
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, out)
	}, false))
	m.HandleFunc("GET /api/customer/returns", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		if s.Care == nil {
			failure(w, shop.ErrNotFound)
			return
		}
		out, err := s.Care.Returns(r.Context(), shop.User{ID: u.ID, Role: "customer"})
		if err != nil {
			failure(w, err)
			return
		}
		if out == nil {
			out = []shop.ReturnRequest{}
		}
		jsonOut(w, http.StatusOK, out)
	}, false))
	m.HandleFunc("GET /api/products/{slug}/reviews", func(w http.ResponseWriter, r *http.Request) {
		if s.Care == nil {
			failure(w, shop.ErrNotFound)
			return
		}
		p, err := s.App.ProductBySlug(r.Context(), r.PathValue("slug"))
		if err != nil {
			failure(w, err)
			return
		}
		if !p.Active {
			failure(w, shop.ErrNotFound)
			return
		}
		out, err := s.Care.Reviews(r.Context(), p.ID, shop.User{})
		if err != nil {
			failure(w, err)
			return
		}
		if out == nil {
			out = []shop.Review{}
		}
		jsonOut(w, http.StatusOK, out)
	})
	m.HandleFunc("GET /api/storefront", func(w http.ResponseWriter, r *http.Request) {
		if s.Catalog != nil {
			settings, err := s.Catalog.Config(r.Context())
			if err != nil {
				failure(w, err)
				return
			}
			collections, err := s.Catalog.Collections(r.Context())
			if err != nil {
				failure(w, err)
				return
			}
			taxonomy, err := s.Catalog.Taxonomy(r.Context())
			if err != nil {
				failure(w, err)
				return
			}
			jsonOut(w, http.StatusOK, map[string]any{"settings": settings.Storefront(), "collections": collections, "taxonomy": taxonomy})
			return
		}
		settings, err := s.App.Settings(r.Context())
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, map[string]any{"settings": settings.Storefront(), "collections": settings.PublicCollections()})
	})
	m.HandleFunc("GET /api/collections", func(w http.ResponseWriter, r *http.Request) {
		if s.Catalog != nil {
			collections, err := s.Catalog.Collections(r.Context())
			if err != nil {
				failure(w, err)
				return
			}
			jsonOut(w, http.StatusOK, collections)
			return
		}
		settings, err := s.App.Settings(r.Context())
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, settings.PublicCollections())
	})
	m.HandleFunc("GET /api/collections/{slug}", func(w http.ResponseWriter, r *http.Request) {
		if s.Catalog != nil {
			q, err := catalogQuery(r)
			if err != nil {
				failure(w, err)
				return
			}
			page, err := s.Catalog.Collection(r.Context(), r.PathValue("slug"), q)
			if err != nil {
				failure(w, err)
				return
			}
			facets, err := s.Catalog.Facets(r.Context())
			if err != nil {
				failure(w, err)
				return
			}
			jsonOut(w, http.StatusOK, struct {
				shop.CollectionPage
				Facets shop.CatalogFacets `json:"facets"`
			}{page, facets})
			return
		}
		settings, err := s.App.Settings(r.Context())
		if err != nil {
			failure(w, err)
			return
		}
		for _, collection := range settings.PublicCollections() {
			if collection.Slug != r.PathValue("slug") {
				continue
			}
			products, err := s.App.Products(r.Context())
			if err != nil {
				failure(w, err)
				return
			}
			byID := map[string]shop.Product{}
			for _, p := range products {
				if p.Active {
					byID[p.ID] = p
				}
			}
			selected := []shop.Product{}
			for _, id := range collection.ProductIDs {
				if p, exists := byID[id]; exists {
					selected = append(selected, p)
				}
			}
			jsonOut(w, http.StatusOK, map[string]any{"collection": collection, "products": selected})
			return
		}
		failure(w, shop.ErrNotFound)
	})
	m.HandleFunc("GET /api/seller/branding", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		out, err := s.App.Branding(r.Context(), u)
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, out)
	}, true))
	m.HandleFunc("POST /api/seller/branding", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		var in commerce.Branding
		if err := decode(w, r, &in); err != nil {
			failure(w, err)
			return
		}
		out, err := s.App.SaveBranding(r.Context(), u, in)
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, out)
	}, true))
	m.HandleFunc("GET /api/seller/collections", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		items, revision, err := s.App.Collections(r.Context(), u)
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, map[string]any{"collections": items, "revision": revision})
	}, true))
	m.HandleFunc("POST /api/seller/collections", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		var in struct {
			Revision   int             `json:"revision"`
			Collection shop.Collection `json:"collection"`
		}
		if err := decode(w, r, &in); err != nil {
			failure(w, err)
			return
		}
		out, revision, err := s.App.SaveCollection(r.Context(), u, in.Revision, in.Collection)
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, map[string]any{"collection": out, "revision": revision})
	}, true))
	m.HandleFunc("POST /api/seller/collections/preview", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		var in struct {
			Collection shop.Collection `json:"collection"`
		}
		if err := decode(w, r, &in); err != nil {
			failure(w, err)
			return
		}
		page, err := s.App.PreviewCollection(r.Context(), u, in.Collection)
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, page)
	}, true))
	m.HandleFunc("GET /api/seller/catalog/facets", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		facets, err := s.App.CatalogFacets(r.Context(), u)
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, facets)
	}, true))
	m.HandleFunc("DELETE /api/seller/collections/{id}", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		var in struct {
			Revision int `json:"revision"`
		}
		if err := decode(w, r, &in); err != nil {
			failure(w, err)
			return
		}
		revision, err := s.App.DeleteCollection(r.Context(), u, in.Revision, r.PathValue("id"))
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, map[string]any{"revision": revision})
	}, true))
	m.HandleFunc("GET /api/seller/analytics", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		days, _ := strconv.Atoi(r.URL.Query().Get("days"))
		if days != 7 && days != 30 && days != 90 {
			days = 30
		}
		out, err := s.App.Analytics(r.Context(), u, time.Now().AddDate(0, 0, -days))
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, out)
	}, true))
	m.HandleFunc("GET /api/admin/gateways/options", s.admin(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		options, err := s.App.GatewayOptions(u)
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, options)
	}))
	m.HandleFunc("GET /api/admin/settings", s.admin(func(w http.ResponseWriter, r *http.Request, _ shop.User) {
		settings, err := s.App.Settings(r.Context())
		if err != nil {
			failure(w, err)
			return
		}
		settings.Theme = settings.Theme.Defaults()
		public := settings.Admin()
		public.GapchiIdentityConfigured = public.GapchiIdentityConfigured || s.GapchiSecret != ""
		jsonOut(w, http.StatusOK, public)
	}))
	m.HandleFunc("GET /api/admin/order-notifications/status", s.admin(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		status, err := s.App.OrderNotificationStatus(r.Context(), u)
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, status)
	}))
	m.HandleFunc("POST /api/admin/order-notifications/test", s.admin(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		var in struct{}
		if err := decode(w, r, &in); err != nil {
			failure(w, err)
			return
		}
		result, err := s.App.TestOrderNotification(r.Context(), u)
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, result)
	}))
	m.HandleFunc("POST /api/admin/settings", s.admin(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		var in shop.Settings
		if err := decode(w, r, &in); err != nil {
			failure(w, err)
			return
		}
		if err := s.App.SaveSettings(r.Context(), u, in); err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, map[string]bool{"ok": true})
	}))
	m.HandleFunc("GET /api/admin/integrations", s.admin(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		items, err := s.App.Integrations(r.Context(), u, s.GapchiSecret != "")
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, items)
	}))
	m.HandleFunc("GET /api/integrations/snappshop/catalog", s.marketplaceCatalog)
}

func (s *Server) marketplaceCatalog(w http.ResponseWriter, r *http.Request) {
	settings, err := s.App.Settings(r.Context())
	if err != nil {
		failure(w, err)
		return
	}
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") || !settings.SnappShop.Enabled || settings.SnappShop.Token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(settings.SnappShop.Token)) != 1 {
		jsonOut(w, http.StatusUnauthorized, map[string]string{"error": "توکن خروجی کاتالوگ معتبر نیست"})
		return
	}
	products, err := s.App.Products(r.Context())
	if err != nil {
		failure(w, err)
		return
	}
	type item struct {
		ID        string `json:"id"`
		ProductID string `json:"productId"`
		SKU       string `json:"sku"`
		Name      string `json:"name"`
		Brand     string `json:"brand"`
		Category  string `json:"category"`
		Price     int64  `json:"price"`
		OldPrice  int64  `json:"oldPrice"`
		Stock     int    `json:"stock"`
		URL       string `json:"url"`
		Image     string `json:"image"`
	}
	items := []item{}
	for _, p := range products {
		if !p.Active {
			continue
		}
		for _, v := range p.Variants {
			image := v.Image
			if image == "" {
				image = p.Image
			}
			if image != "" {
				image = s.Origin + image
			}
			items = append(items, item{v.ID, p.ID, v.SKU, p.Name + " " + v.Name, p.Brand, p.Category, v.Price, v.OldPrice, v.Stock, s.Origin + "/products/" + url.PathEscape(p.Slug) + "?variant=" + url.QueryEscape(v.ID), image})
		}
	}
	jsonOut(w, http.StatusOK, map[string]any{"format": "storefront.catalog.v1", "currency": "IRR", "updatedAt": time.Now().UTC(), "items": items, "note": "خروجی برای تطبیق با قرارداد شریک اسنپ‌شاپ؛ این مسیر API رسمی اسنپ‌شاپ نیست."})
}
