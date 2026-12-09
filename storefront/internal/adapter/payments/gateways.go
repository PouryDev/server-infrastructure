// Package payments contains provider-specific protocols, never commerce decisions.
package payments

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/PouryDev/storefront/internal/usecase/commerce"
)

const (
	sandboxCredential = "provider-sandbox"
	zibalOrigin       = "https://gateway.zibal.ir"
	zibalTestMerchant = "zibal"
	zarinpalOrigin    = "https://payment.zarinpal.com"
	zarinpalSandbox   = "https://sandbox.zarinpal.com"
	zarinpalTestID    = "00000000-0000-4000-8000-000000000001"
)

// ConfigureSandbox marks newly provisioned or existing demo gateway descriptors.
// An already marked descriptor retains the owner's enabled/disabled preference.
func ConfigureSandbox(g *shop.Gateway) bool {
	if g.Sandbox {
		return false
	}
	switch g.ID {
	case "zibal":
		g.Name = "زیبال آزمایشی"
	case "zarinpal":
		g.Name = "زرین‌پال آزمایشی"
	default:
		return false
	}
	g.Sandbox = true
	g.Enabled = true
	g.Credential = sandboxCredential
	g.Description = "محیط آزمایشی رسمی ارائه‌دهنده؛ بدون برداشت وجه"
	return true
}

type Registry struct {
	Providers map[string]commerce.PaymentProvider
}

func (r Registry) Provider(id string) (commerce.PaymentProvider, bool) {
	p, ok := r.Providers[id]
	return p, ok
}
func New(demo bool, origin string) Registry {
	r := Registry{Providers: map[string]commerce.PaymentProvider{}}
	client := &http.Client{
		Timeout: 15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	for _, id := range []string{"zibal", "zarinpal"} {
		r.Providers[id] = &Gateway{Kind: id, Client: client, sandbox: demo}
	}
	for _, id := range []string{"snappay", "digipay", "azkivam", "torobpay", "tara"} {
		if demo {
			r.Providers[id] = Unavailable{Kind: id}
		} else {
			r.Providers[id] = &BNPL{Kind: id, Client: client, Origin: origin}
		}
	}
	if demo {
		r.Providers["demo"] = &Demo{Origin: origin}
	}
	return r
}

type Gateway struct {
	Kind, Base string
	Client     *http.Client
	sandbox    bool
}

func (g *Gateway) ID() string      { return g.Kind }
func (g *Gateway) Available() bool { return true }
func (g *Gateway) ValidateConfiguration(c shop.Gateway) error {
	if g.sandbox {
		if !c.Sandbox || c.Credential != sandboxCredential {
			return fmt.Errorf("%w: پیکربندی درگاه آزمایشی معتبر نیست", shop.ErrInvalid)
		}
		return nil
	}
	if c.Sandbox || c.Credential == sandboxCredential ||
		(g.Kind == "zibal" && c.Credential == zibalTestMerchant) ||
		(g.Kind == "zarinpal" && c.Credential == zarinpalTestID) ||
		strings.TrimSpace(c.Credential) == "" {
		return fmt.Errorf("%w: شناسه پذیرنده درگاه معتبر نیست", shop.ErrInvalid)
	}
	return nil
}

func (g *Gateway) merchant(c shop.Gateway) (string, error) {
	if err := g.ValidateConfiguration(c); err != nil {
		return "", err
	}
	if !g.sandbox {
		return c.Credential, nil
	}
	if g.Kind == "zibal" {
		return zibalTestMerchant, nil
	}
	return zarinpalTestID, nil
}

func (g *Gateway) origin() string {
	if g.Kind == "zibal" {
		return zibalOrigin
	}
	if g.sandbox {
		return zarinpalSandbox
	}
	return zarinpalOrigin
}

func (g *Gateway) post(ctx context.Context, path string, in, out any) error {
	b, e := json.Marshal(in)
	if e != nil {
		return e
	}
	base := g.Base
	if base == "" {
		if g.Kind == "zibal" {
			base = g.origin() + "/v1"
		} else {
			base = g.origin() + "/pg/v4/payment"
		}
	}
	req, e := http.NewRequestWithContext(ctx, "POST", base+path, bytes.NewReader(b))
	if e != nil {
		return e
	}
	req.Header.Set("Content-Type", "application/json")
	res, e := g.Client.Do(req)
	if e != nil {
		return fmt.Errorf("درگاه در دسترس نیست")
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("درگاه درخواست را نپذیرفت")
	}
	if e = json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out); e != nil {
		return fmt.Errorf("پاسخ درگاه معتبر نیست")
	}
	return nil
}
func (g *Gateway) Request(ctx context.Context, c shop.Gateway, in commerce.PaymentRequest) (commerce.PaymentResult, error) {
	merchant, err := g.merchant(c)
	if err != nil {
		return commerce.PaymentResult{}, err
	}
	if g.Kind == "zibal" {
		var out struct {
			Result  int   `json:"result"`
			TrackID int64 `json:"trackId"`
		}
		body := map[string]any{"merchant": merchant, "amount": in.Amount, "callbackUrl": in.Callback, "description": "سفارش " + in.OrderID, "orderId": in.OrderID}
		if !g.sandbox && in.Phone != "" {
			body["mobile"] = localPhone(in.Phone)
		}
		e := g.post(ctx, "/request", body, &out)
		if e != nil {
			return commerce.PaymentResult{}, e
		}
		if out.Result != 100 || out.TrackID <= 0 {
			return commerce.PaymentResult{}, fmt.Errorf("زیبال درخواست پرداخت را نپذیرفت")
		}
		id := strconv.FormatInt(out.TrackID, 10)
		return commerce.PaymentResult{Authority: id, URL: g.origin() + "/start/" + id}, nil
	}
	var out struct {
		Data struct {
			Code      int    `json:"code"`
			Authority string `json:"authority"`
		} `json:"data"`
	}
	metadata := map[string]string{"order_id": in.OrderID}
	if !g.sandbox && in.Phone != "" {
		metadata["mobile"] = localPhone(in.Phone)
	}
	e := g.post(ctx, "/request.json", map[string]any{"merchant_id": merchant, "amount": in.Amount, "currency": "IRR", "callback_url": in.Callback, "description": "سفارش " + in.OrderID, "metadata": metadata}, &out)
	if e != nil {
		return commerce.PaymentResult{}, e
	}
	if out.Data.Code != 100 || !g.acceptsZarinpalAuthority(out.Data.Authority) {
		return commerce.PaymentResult{}, fmt.Errorf("زرین‌پال درخواست پرداخت را نپذیرفت")
	}
	return commerce.PaymentResult{Authority: out.Data.Authority, URL: g.origin() + "/pg/StartPay/" + url.PathEscape(out.Data.Authority)}, nil
}

func (g *Gateway) acceptsZarinpalAuthority(authority string) bool {
	return authority != "" && strings.HasPrefix(authority, "S") == g.sandbox
}

func (g *Gateway) Verify(ctx context.Context, c shop.Gateway, o shop.Order) (string, error) {
	merchant, err := g.merchant(c)
	if err != nil {
		return "", err
	}
	if g.Kind == "zibal" {
		id, e := strconv.ParseInt(o.Authority, 10, 64)
		if e != nil {
			return "", e
		}
		type zibalVerification struct {
			Result    int         `json:"result"`
			Status    int         `json:"status"`
			Amount    int64       `json:"amount"`
			RefNumber json.Number `json:"refNumber"`
			OrderID   string      `json:"orderId"`
		}
		var out zibalVerification
		body := map[string]any{"merchant": merchant, "trackId": id}
		e = g.post(ctx, "/verify", body, &out)
		if e != nil {
			return "", e
		}
		if out.Result == 201 {
			out = zibalVerification{}
			if e = g.post(ctx, "/inquiry", body, &out); e != nil {
				return "", e
			}
		}
		if out.Result != 100 || out.Status != 1 {
			return "", fmt.Errorf("تأیید زیبال تکمیل نشد؛ وضعیت تراکنش باید بررسی شود")
		}
		if out.Amount != o.Quote.Total || out.OrderID != o.ID {
			return "", fmt.Errorf("اطلاعات تأیید زیبال با سفارش همخوانی ندارد")
		}
		if out.RefNumber == "" {
			// Zibal returns a null bank reference for its no-charge test merchant.
			if g.sandbox {
				return "TEST-ZIBAL-" + o.Authority, nil
			}
			return "", fmt.Errorf("زیبال شماره مرجع پرداخت را برنگرداند")
		}
		return out.RefNumber.String(), nil
	}
	if !g.acceptsZarinpalAuthority(o.Authority) {
		return "", shop.ErrInvalid
	}
	var out struct {
		Data struct {
			Code  int         `json:"code"`
			RefID json.Number `json:"ref_id"`
			Order string      `json:"order_id"`
		} `json:"data"`
	}
	e := g.post(ctx, "/verify.json", map[string]any{"merchant_id": merchant, "amount": o.Quote.Total, "authority": o.Authority}, &out)
	if e != nil {
		return "", e
	}
	if (out.Data.Code != 100 && out.Data.Code != 101) || out.Data.RefID == "" || (out.Data.Order != "" && out.Data.Order != o.ID) {
		return "", fmt.Errorf("پرداخت تأیید نشده است")
	}
	return out.Data.RefID.String(), nil
}

// Unavailable explicitly prevents enabling partner integrations before their contracts are configured.
type Unavailable struct{ Kind string }

func (p Unavailable) ID() string      { return p.Kind }
func (p Unavailable) Available() bool { return false }
func (p Unavailable) Request(context.Context, shop.Gateway, commerce.PaymentRequest) (commerce.PaymentResult, error) {
	return commerce.PaymentResult{}, fmt.Errorf("اتصال پذیرندگی %s آماده نیست", p.Kind)
}
func (p Unavailable) Verify(context.Context, shop.Gateway, shop.Order) (string, error) {
	return "", fmt.Errorf("اتصال پذیرندگی %s آماده نیست", p.Kind)
}

type Demo struct{ Origin string }

func (d *Demo) ID() string      { return "demo" }
func (d *Demo) Available() bool { return true }
func (d *Demo) Request(_ context.Context, _ shop.Gateway, r commerce.PaymentRequest) (commerce.PaymentResult, error) {
	return commerce.PaymentResult{Authority: "demo-" + r.OrderID, URL: d.Origin + "/payment/demo/" + r.OrderID}, nil
}
func (d *Demo) Verify(_ context.Context, _ shop.Gateway, o shop.Order) (string, error) {
	if o.Authority != "demo-"+o.ID {
		return "", shop.ErrInvalid
	}
	return "TEST-" + o.ID[:8], nil
}
