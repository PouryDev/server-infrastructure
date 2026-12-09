package payments

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/PouryDev/storefront/internal/usecase/commerce"
)

func TestZarinpalUsesSavedRialAmount(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in["amount"] != float64(150000) {
			t.Error(in)
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/request.json" {
			if in["currency"] != "IRR" {
				t.Error(in)
			}
			_, _ = w.Write([]byte(`{"data":{"code":100,"authority":"A123"}}`))
		} else {
			if in["authority"] != "A123" {
				t.Error(in)
			}
			_, _ = w.Write([]byte(`{"data":{"code":101,"ref_id":123456}}`))
		}
	}))
	defer server.Close()
	g := Gateway{Kind: "zarinpal", Base: server.URL, Client: server.Client()}
	c := shop.Gateway{Credential: "merchant"}
	p, e := g.Request(context.Background(), c, commerce.PaymentRequest{Amount: 150000})
	if e != nil || p.Authority != "A123" {
		t.Fatal(p, e)
	}
	ref, e := g.Verify(context.Background(), c, shop.Order{Authority: "A123", Quote: shop.Quote{Total: 150000}})
	if e != nil || ref != "123456" {
		t.Fatal(ref, e)
	}
}
func TestMalformedGatewayNeverSucceeds(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{"result":100}`)) }))
	defer server.Close()
	g := Gateway{Kind: "zibal", Base: server.URL, Client: server.Client()}
	if _, e := g.Request(context.Background(), shop.Gateway{Credential: "merchant"}, commerce.PaymentRequest{Amount: 100000}); e == nil {
		t.Fatal("missing track accepted")
	}
}

func TestZibalAlreadyVerifiedRequiresMatchingInquiry(t *testing.T) {
	inquiry := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/verify" {
			_, _ = w.Write([]byte(`{"result":201}`))
			return
		}
		if r.URL.Path != "/inquiry" {
			t.Error(r.URL.Path)
		}
		inquiry = true
		_, _ = w.Write([]byte(`{"result":100,"status":1,"amount":100000,"refNumber":123,"orderId":"order"}`))
	}))
	defer server.Close()
	g := Gateway{Kind: "zibal", Base: server.URL, Client: server.Client()}
	ref, e := g.Verify(context.Background(), shop.Gateway{Credential: "merchant"}, shop.Order{ID: "order", Authority: "123", Quote: shop.Quote{Total: 100000}})
	if e != nil || ref != "123" || !inquiry {
		t.Fatal(ref, e)
	}
	if _, e = g.Verify(context.Background(), shop.Gateway{Credential: "merchant"}, shop.Order{ID: "other", Authority: "123", Quote: shop.Quote{Total: 100000}}); e == nil {
		t.Fatal("order substitution accepted")
	}
}

func TestDemoCannotActivateLiveGateways(t *testing.T) {
	demo := New(true, "http://shoptest.localhost")
	live := New(false, "https://shop.example")
	for _, id := range []string{"snappay", "digipay", "azkivam", "torobpay", "tara"} {
		p, ok := demo.Provider(id)
		if !ok || p.Available() {
			t.Fatalf("live gateway %s available in demo", id)
		}
		p, ok = live.Provider(id)
		if !ok || !p.Available() {
			t.Fatal(id)
		}
	}
	if p, ok := demo.Provider("demo"); !ok || !p.Available() {
		t.Fatal("demo provider missing")
	}
	if _, ok := live.Provider("demo"); ok {
		t.Fatal("demo provider in live registry")
	}
	for _, id := range []string{"zibal", "zarinpal"} {
		demoProvider, _ := demo.Provider(id)
		liveProvider, _ := live.Provider(id)
		sandbox := shop.Gateway{ID: id}
		if !ConfigureSandbox(&sandbox) || !sandbox.Sandbox || !sandbox.Enabled {
			t.Fatal(sandbox)
		}
		sandbox.Enabled = false
		if ConfigureSandbox(&sandbox) || sandbox.Enabled {
			t.Fatal("owner preference overwritten")
		}
		liveConfig := shop.Gateway{ID: id, Credential: "live-merchant"}
		if _, err := demoProvider.Request(context.Background(), liveConfig, commerce.PaymentRequest{}); err == nil {
			t.Fatal("live merchant accepted in demo", id)
		}
		if _, err := liveProvider.Request(context.Background(), sandbox, commerce.PaymentRequest{}); err == nil {
			t.Fatal("sandbox config accepted in live shop", id)
		}
	}
}

func TestZarinpalSandboxUsesOfficialHostAndTestMerchant(t *testing.T) {
	g := &Gateway{Kind: "zarinpal", sandbox: true, Client: &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host != "sandbox.zarinpal.com" || r.URL.Path != "/pg/v4/payment/request.json" {
				t.Fatal(r.URL)
			}
			var in struct {
				Merchant string            `json:"merchant_id"`
				Metadata map[string]string `json:"metadata"`
			}
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Merchant != zarinpalTestID || in.Metadata["order_id"] != "order" || in.Metadata["mobile"] != "" {
				t.Fatal(in, err)
			}
			w := httptest.NewRecorder()
			_, _ = w.WriteString(`{"data":{"code":100,"authority":"S123"}}`)
			return w.Result(), nil
		}),
	}}
	cfg := shop.Gateway{ID: "zarinpal"}
	ConfigureSandbox(&cfg)
	result, err := g.Request(context.Background(), cfg, commerce.PaymentRequest{OrderID: "order", Amount: 150000, Phone: "+989121234567"})
	if err != nil || result.Authority != "S123" || result.URL != "https://sandbox.zarinpal.com/pg/StartPay/S123" {
		t.Fatal(result, err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestZibalSandboxKeepsVerifiedReferenceWithoutBankReference(t *testing.T) {
	verified := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Merchant string `json:"merchant"`
			TrackID  int64  `json:"trackId"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Merchant != zibalTestMerchant || in.TrackID != 123 {
			t.Error(in, err)
		}
		if r.URL.Path == "/verify" {
			if verified {
				_, _ = w.Write([]byte(`{"result":201}`))
				return
			}
			verified = true
		} else if r.URL.Path != "/inquiry" {
			t.Error(r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"result":100,"status":1,"amount":100000,"refNumber":null,"orderId":"order"}`))
	}))
	defer server.Close()
	g := Gateway{Kind: "zibal", Base: server.URL, Client: server.Client(), sandbox: true}
	cfg := shop.Gateway{ID: "zibal"}
	ConfigureSandbox(&cfg)
	order := shop.Order{ID: "order", Authority: "123", Quote: shop.Quote{Total: 100000}}
	for range 2 {
		reference, err := g.Verify(context.Background(), cfg, order)
		if err != nil || reference != "TEST-ZIBAL-123" {
			t.Fatal(reference, err)
		}
	}
	order.Quote.Total++
	if _, err := g.Verify(context.Background(), cfg, order); err == nil {
		t.Fatal("sandbox accepted amount mismatch")
	}
}
