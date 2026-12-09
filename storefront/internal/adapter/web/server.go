// Package web adapts storefront HTTP API requests to application calls.
package web

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/PouryDev/storefront/internal/usecase/care"
	"github.com/PouryDev/storefront/internal/usecase/commerce"
	"github.com/PouryDev/storefront/internal/usecase/identity"
	"github.com/PouryDev/storefront/internal/usecase/syndication"
)

type Server struct {
	TryOn   *TryOn
	Care    *care.Service
	Catalog PublicCatalog

	Feed        *syndication.Service
	TorobVerify func(string, string) error

	uploadSlots chan struct{}

	Ready func(context.Context) error

	App                 *commerce.Service
	Auth                *identity.Service
	Origin, Uploads     string
	Favicon             string
	GapchiSecret        string
	GapchiCommerceToken string
	Demo                bool
}

func New(s Server) *Server {
	s.uploadSlots = make(chan struct{}, 2)
	return &s
}

func (s *Server) current(r *http.Request) (shop.User, string) {
	c, e := r.Cookie("shop_session")
	if e != nil {
		return shop.User{}, ""
	}
	u, csrf, e := s.Auth.Current(r.Context(), c.Value)
	if e != nil {
		return shop.User{}, ""
	}
	return u, csrf
}
func jsonOut(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
func failure(w http.ResponseWriter, e error) {
	code := 400
	if errors.Is(e, shop.ErrForbidden) {
		code = 403
	}
	if errors.Is(e, shop.ErrNotFound) {
		code = 404
	}
	if errors.Is(e, shop.ErrConflict) {
		code = 409
	}
	slog.Warn("storefront request rejected", "kind", code)

	message := e.Error()
	safe := false
	for _, r := range message {
		if r >= 0x0600 && r <= 0x06ff {
			safe = true
			break
		}
	}
	if !safe {
		slog.Error("storefront internal request failure", "error", e)
		message = "انجام درخواست ممکن نشد؛ دوباره تلاش کنید."
		code = 503
	}
	jsonOut(w, code, map[string]string{"error": message})
}
func decode(w http.ResponseWriter, r *http.Request, v any) error {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10))
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		return shop.ErrInvalid
	}
	if d.Decode(&struct{}{}) != io.EOF {
		return shop.ErrInvalid
	}
	return nil
}
func (s *Server) protected(fn func(http.ResponseWriter, *http.Request, shop.User), manage bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, csrf := s.current(r)
		if u.ID == "" {
			jsonOut(w, 401, map[string]string{"error": "برای ادامه وارد حساب خود شوید"})
			return
		}
		if manage && !u.CanManage() {
			failure(w, shop.ErrForbidden)
			return
		}
		if r.Method != "GET" && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(csrf)) != 1 {
			failure(w, shop.ErrForbidden)
			return
		}
		fn(w, r, u)
	}
}
func (s *Server) Handler() http.Handler {
	m := http.NewServeMux()
	s.careRoutes(m)
	s.assistantCommerceRoutes(m)
	s.torobRoutes(m)
	s.deliveryRoutes(m)
	s.customerRoutes(m)
	s.taxonomyRoutes(m)
	s.dashboardRoutes(m)
	s.managementPageRoutes(m)
	s.catalogRoutes(m)
	s.paymentRoutes(m)
	s.storefrontRoutes(m)
	s.tryOnRoutes(m)
	s.wishlistRoutes(m)
	s.rankingRoutes(m)
	s.pageRoutes(m)
	s.seoRoutes(m)
	s.authenticationRoutes(m)
	m.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if s.Ready != nil {
			if e := s.Ready(r.Context()); e != nil {
				jsonOut(w, 503, map[string]string{"status": "unavailable"})
				return
			}
		}
		jsonOut(w, 200, map[string]string{"status": "ready"})
	})
	m.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { jsonOut(w, 200, map[string]string{"status": "ok"}) })
	m.HandleFunc("GET /api/support/identity", s.protected(s.supportIdentity, false))
	m.HandleFunc("GET /api/session", func(w http.ResponseWriter, r *http.Request) {
		u, c := s.current(r)
		jsonOut(w, 200, map[string]any{"user": u, "csrf": c, "demo": s.Demo})
	})
	m.HandleFunc("POST /api/auth/otp", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Phone string `json:"phone"`
		}
		if e := decode(w, r, &in); e != nil {
			failure(w, e)
			return
		}
		code, e := s.Auth.RequestOTP(r.Context(), in.Phone, r.Header.Get("X-Real-IP"))
		if e != nil {
			failure(w, e)
			return
		}
		jsonOut(w, 200, map[string]string{"message": "کد ورود ارسال شد", "demoCode": code})
	})
	m.HandleFunc("POST /api/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Phone    string `json:"phone"`
			Password string `json:"password"`
			Code     string `json:"code"`
		}
		if e := decode(w, r, &in); e != nil {
			failure(w, e)
			return
		}
		u, t, c, e := s.Auth.Authenticate(r.Context(), in.Phone, in.Password, in.Code, r.Header.Get("X-Real-IP"))
		if e != nil {
			failure(w, e)
			return
		}
		secure := strings.HasPrefix(s.Origin, "https:")
		http.SetCookie(w, &http.Cookie{Name: "shop_session", Value: t, Path: "/", HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode, MaxAge: 86400})
		jsonOut(w, 200, map[string]any{"user": u, "csrf": c})
	})
	m.HandleFunc("POST /api/auth/logout", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		c, _ := r.Cookie("shop_session")
		if e := s.Auth.Logout(r.Context(), c.Value); e != nil {
			failure(w, e)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "shop_session", Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		jsonOut(w, 200, map[string]bool{"ok": true})
	}, false))
	m.HandleFunc("POST /api/auth/password", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		var in struct {
			Password string `json:"password"`
		}
		if e := decode(w, r, &in); e != nil {
			failure(w, e)
			return
		}
		if e := s.Auth.Password(r.Context(), u, in.Password); e != nil {
			failure(w, e)
			return
		}
		jsonOut(w, 200, map[string]bool{"ok": true})
	}, false))
	m.HandleFunc("POST /api/quote", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		var in struct {
			Lines    []shop.CartLine        `json:"lines"`
			Code     string                 `json:"code"`
			Delivery shop.DeliverySelection `json:"delivery"`
		}
		if e := decode(w, r, &in); e != nil {
			failure(w, e)
			return
		}
		q, e := s.App.QuoteDelivery(r.Context(), u, in.Lines, in.Code, in.Delivery)
		if e != nil {
			failure(w, e)
			return
		}
		jsonOut(w, 200, q)
	}, false))
	m.HandleFunc("POST /api/checkout", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		var in commerce.Checkout
		if e := decode(w, r, &in); e != nil {
			failure(w, e)
			return
		}
		in.ClientIP = r.Header.Get("X-Real-IP")
		o, next, e := s.App.Checkout(r.Context(), u, in)
		if e != nil {
			failure(w, e)
			return
		}
		if o.Gateway == "free" {
			next = "/api/orders/" + o.ID
		}
		jsonOut(w, 201, map[string]any{"order": o, "redirect": next})
	}, false))
	m.HandleFunc("POST /api/uploads", s.protected(s.upload, false))
	m.HandleFunc("GET /api/uploads/{id}", s.protected(s.download, false))
	m.HandleFunc("POST /api/seller/media", s.protected(s.mediaUpload, true))
	m.HandleFunc("GET /media/{id}", s.media)
	m.HandleFunc("GET /assets/{name}", s.asset)
	m.HandleFunc("GET /api/orders", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		o, e := s.App.Orders(r.Context(), u)
		if e != nil {
			failure(w, e)
			return
		}
		jsonOut(w, 200, o)
	}, false))
	m.HandleFunc("GET /api/orders/{id}", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		order, err := s.App.CustomerOrder(r.Context(), u, r.PathValue("id"))
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, order)
	}, false))
	m.HandleFunc("POST /api/orders/{id}/cancel", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		if e := s.App.CancelOrder(r.Context(), u, r.PathValue("id")); e != nil {
			failure(w, e)
			return
		}
		jsonOut(w, 200, map[string]bool{"ok": true})
	}, false))
	m.HandleFunc("GET /api/seller/settings", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		settings, err := s.App.Settings(r.Context())
		if err != nil {
			failure(w, err)
			return
		}
		if u.Role != "admin" {
			settings = settings.Seller()
		}
		if u.Role == "admin" {
			jsonOut(w, http.StatusOK, settings.Admin())
		} else {
			jsonOut(w, http.StatusOK, settings.Public())
		}
	}, true))
	m.HandleFunc("POST /api/seller/settings", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		var in shop.Settings
		if e := decode(w, r, &in); e != nil {
			failure(w, e)
			return
		}
		if e := s.App.SaveSettings(r.Context(), u, in); e != nil {
			failure(w, e)
			return
		}
		jsonOut(w, 200, map[string]bool{"ok": true})
	}, true))
	m.HandleFunc("POST /api/seller/products", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		p, e := decodeProduct(w, r)
		if e != nil {
			failure(w, e)
			return
		}
		if e := s.App.SaveProduct(r.Context(), u, p); e != nil {
			failure(w, e)
			return
		}
		jsonOut(w, 200, map[string]bool{"ok": true})
	}, true))
	m.HandleFunc("GET /api/seller/analytics.csv", s.protected(s.analyticsCSV, true))
	m.HandleFunc("GET /api/seller/campaigns", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		ds, e := s.App.Campaigns(r.Context(), u)
		if e != nil {
			failure(w, e)
			return
		}
		jsonOut(w, 200, ds)
	}, true))
	m.HandleFunc("POST /api/seller/campaigns", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		var d shop.Discount
		if e := decode(w, r, &d); e != nil {
			failure(w, e)
			return
		}
		if e := s.App.SaveCampaign(r.Context(), u, d); e != nil {
			failure(w, e)
			return
		}
		jsonOut(w, 200, map[string]bool{"ok": true})
	}, true))
	m.HandleFunc("POST /api/seller/orders/{id}", s.protected(func(w http.ResponseWriter, r *http.Request, u shop.User) {
		var in struct {
			Status string `json:"status"`
		}
		if e := decode(w, r, &in); e != nil {
			failure(w, e)
			return
		}
		if e := s.App.UpdateOrder(r.Context(), u, r.PathValue("id"), in.Status); e != nil {
			failure(w, e)
			return
		}
		jsonOut(w, 200, map[string]bool{"ok": true})
	}, true))
	m.HandleFunc("POST /api/events", func(w http.ResponseWriter, r *http.Request) {
		settings, err := s.App.Settings(r.Context())
		if err != nil || !settings.Modules["analytics"] {
			w.WriteHeader(404)
			return
		}
		var e shop.Event
		if err := decode(w, r, &e); err != nil {
			failure(w, err)
			return
		}
		if !slices.Contains([]string{"page_view", "product_view", "add_to_cart", "begin_checkout"}, e.Kind) || len(e.Session) > 80 || len(e.Campaign) > 100 || len(e.Source) > 100 || len(e.ProductID) > 100 {
			failure(w, shop.ErrInvalid)
			return
		}
		if err := s.App.Track(r.Context(), e); err != nil {
			failure(w, err)
			return
		}
		w.WriteHeader(204)
	})
	expected, _ := url.Parse(s.Origin)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		frameSources := "https:"
		if expected != nil && localHostname(expected.Hostname()) {
			frameSources += " http://localhost http://*.localhost"
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: https://trustseal.enamad.ir https://logo.enamad.ir; style-src 'self' 'unsafe-inline'; script-src 'self'; font-src 'self'; connect-src 'self'; frame-src "+frameSources+"; form-action 'self' https:; frame-ancestors 'none'; base-uri 'none'; object-src 'none'")
		connectorRequest := strings.HasPrefix(r.URL.Path, assistantCommercePath) && s.assistantCredentialsValid(r)
		if r.URL.Path != "/healthz" && r.Host != expected.Host && !connectorRequest {
			http.Error(w, "Unexpected host", http.StatusForbidden)
			return
		}
		if r.URL.Path != torobPath && !strings.HasPrefix(r.URL.Path, "/payment/callback/") && !strings.HasPrefix(r.URL.Path, assistantCommercePath) && r.Method != "GET" && r.Method != "HEAD" && (r.Header.Get("Origin") != s.Origin || r.Header.Get("Sec-Fetch-Site") == "cross-site") {
			failure(w, shop.ErrForbidden)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/payment/") {
			w.Header().Set("Cache-Control", "private, no-store")
			w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
		defer cancel()
		m.ServeHTTP(w, r.WithContext(ctx))
	})
}
func (s *Server) supportIdentity(w http.ResponseWriter, r *http.Request, u shop.User) {
	settings, e := s.App.Settings(r.Context())
	secret := settings.GapchiIdentitySecret
	if secret == "" {
		secret = s.GapchiSecret
	}
	if e != nil || !settings.Modules["support"] || settings.GapchiURL == "" || settings.GapchiChannel == "" || secret == "" {
		failure(w, shop.ErrNotFound)
		return
	}
	ts := time.Now().Unix()
	external := s.Origin + ":" + u.ID
	// Gapchi's session API accepts external_id up to 100 characters. Preserve
	// readable existing identifiers, and bound stores with long custom domains.
	if len(external) > 100 {
		digest := sha256.Sum256([]byte(external))
		external = "storefront:" + hex.EncodeToString(digest[:])
	}
	name := []rune(u.Name)
	if len(name) > 100 {
		name = name[:100]
	}
	payload := fmt.Sprintf("%s:%s:%d", settings.GapchiChannel, external, ts)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(payload))
	jsonOut(w, 200, map[string]any{"external_id": external, "name": string(name), "phone": u.Phone, "locale": "fa", "timestamp": ts, "signature": hex.EncodeToString(mac.Sum(nil))})
}
