package web

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	contract "github.com/PouryDev/storefront/internal/domain/commercecontract"
	"github.com/PouryDev/storefront/internal/domain/shop"
)

const assistantCommercePath = "/api/integrations/gapchi/v1/"
const assistantCartLifetime = 30 * time.Minute

func localHostname(host string) bool {
	return host == "localhost" || strings.HasSuffix(host, ".localhost")
}

type assistantCartHandoff struct {
	Version   string               `json:"version"`
	ExpiresAt int64                `json:"expires_at"`
	Request   contract.CartRequest `json:"request"`
}

func (s *Server) assistantCredentialsValid(r *http.Request) bool {
	if len(s.GapchiCommerceToken) < 32 {
		return false
	}
	want, got := sha256.Sum256([]byte("Bearer "+s.GapchiCommerceToken)), sha256.Sum256([]byte(r.Header.Get("Authorization")))
	return subtle.ConstantTimeCompare(want[:], got[:]) == 1
}

func (s *Server) assistantAuthorized(fn http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if len(s.GapchiCommerceToken) < 32 {
			http.NotFound(w, r)
			return
		}
		if !s.assistantCredentialsValid(r) {
			jsonOut(w, http.StatusUnauthorized, map[string]string{"error": "invalid connector credentials"})
			return
		}
		fn(w, r)
	}
}

func (s *Server) assistantCommerceRoutes(m *http.ServeMux) {
	m.HandleFunc("GET "+assistantCommercePath+"manifest", s.assistantAuthorized(func(w http.ResponseWriter, r *http.Request) {
		manifest, err := s.App.AssistantManifest(r.Context())
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, manifest)
	}))
	m.HandleFunc("GET "+assistantCommercePath+"catalog", s.assistantAuthorized(func(w http.ResponseWriter, r *http.Request) {
		limit := 100
		if raw := r.URL.Query().Get("limit"); raw != "" {
			value, err := strconv.Atoi(raw)
			if err != nil {
				failure(w, shop.ErrInvalid)
				return
			}
			limit = value
		}
		page, err := s.App.AssistantCatalog(r.Context(), r.URL.Query().Get("cursor"), limit)
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, page)
	}))
	m.HandleFunc("GET "+assistantCommercePath+"products/{id}", s.assistantAuthorized(func(w http.ResponseWriter, r *http.Request) {
		product, err := s.App.AssistantProduct(r.Context(), r.PathValue("id"))
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, product)
	}))
	m.HandleFunc("GET "+assistantCommercePath+"products/{id}/complements", s.assistantAuthorized(func(w http.ResponseWriter, r *http.Request) {
		products, err := s.App.AssistantComplements(r.Context(), r.PathValue("id"))
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, products)
	}))
	m.HandleFunc("POST "+assistantCommercePath+"cart/quote", s.assistantAuthorized(func(w http.ResponseWriter, r *http.Request) {
		var request contract.CartRequest
		if err := decode(w, r, &request); err != nil {
			failure(w, err)
			return
		}
		quote, err := s.App.AssistantQuote(r.Context(), request)
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, quote)
	}))
	m.HandleFunc("POST "+assistantCommercePath+"checkout", s.assistantAuthorized(func(w http.ResponseWriter, r *http.Request) {
		var request contract.CartRequest
		if err := decode(w, r, &request); err != nil {
			failure(w, err)
			return
		}
		if len(request.Lines) == 0 {
			failure(w, shop.ErrInvalid)
			return
		}
		quote, err := s.App.AssistantQuote(r.Context(), request)
		if err != nil {
			failure(w, err)
			return
		}
		expires := time.Now().Add(assistantCartLifetime).Truncate(time.Second)
		token, err := s.signAssistantCart(request, expires)
		if err != nil {
			failure(w, err)
			return
		}
		jsonOut(w, http.StatusOK, contract.Checkout{URL: s.Origin + "/checkout#gapchi_cart=" + url.QueryEscape(token), ExpiresAt: expires, Quote: quote})
	}))
	// Browser redemption needs possession of the scoped signed handoff, not a store login.
	// The server's same-origin middleware still applies, and no order/payment is created.
	m.HandleFunc("POST /api/support/cart", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Token string `json:"token"`
		}
		if err := decode(w, r, &input); err != nil {
			failure(w, err)
			return
		}
		request, err := s.verifyAssistantCart(input.Token, time.Now())
		if err != nil {
			failure(w, err)
			return
		}
		quote, err := s.App.AssistantQuote(r.Context(), request)
		if err != nil {
			failure(w, err)
			return
		}
		lines := make([]shop.CartLine, 0, len(request.Lines))
		for _, line := range request.Lines {
			lines = append(lines, shop.CartLine{ProductID: line.ProductID, VariantID: line.VariantID, Quantity: int(line.Quantity), Attachments: []string{}})
		}
		jsonOut(w, http.StatusOK, map[string]any{"lines": lines, "quote": quote})
	})
}

func (s *Server) signAssistantCart(request contract.CartRequest, expires time.Time) (string, error) {
	raw, err := json.Marshal(assistantCartHandoff{Version: contract.Version, ExpiresAt: expires.Unix(), Request: request})
	if err != nil {
		return "", err
	}
	payload := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, []byte(s.GapchiCommerceToken))
	_, _ = mac.Write([]byte("gapchi.checkout.v1:" + payload))
	return payload + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

func (s *Server) verifyAssistantCart(token string, now time.Time) (contract.CartRequest, error) {
	var handoff assistantCartHandoff
	if len(s.GapchiCommerceToken) < 32 || len(token) > 24000 {
		return handoff.Request, shop.ErrForbidden
	}
	payload, signature, ok := strings.Cut(token, ".")
	if !ok {
		return handoff.Request, shop.ErrForbidden
	}
	got, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil {
		return handoff.Request, shop.ErrForbidden
	}
	mac := hmac.New(sha256.New, []byte(s.GapchiCommerceToken))
	_, _ = mac.Write([]byte("gapchi.checkout.v1:" + payload))
	if !hmac.Equal(got, mac.Sum(nil)) {
		return handoff.Request, shop.ErrForbidden
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil || json.Unmarshal(raw, &handoff) != nil || handoff.Version != contract.Version || handoff.ExpiresAt <= now.Unix() || handoff.ExpiresAt > now.Add(assistantCartLifetime+time.Minute).Unix() || len(handoff.Request.Lines) == 0 {
		return contract.CartRequest{}, shop.ErrForbidden
	}
	return handoff.Request, nil
}
