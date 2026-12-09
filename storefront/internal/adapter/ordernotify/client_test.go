package ordernotify

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

const testToken = "12345:secret_CREDENTIAL_never_log"

func testConfig(provider string) shop.OrderNotificationSettings {
	return shop.OrderNotificationSettings{Enabled: true, Provider: provider, BotToken: testToken, GroupID: "-1001234567890"}
}

func testOrder() shop.Order {
	return shop.Order{ID: "e915eec8-83ed-4d74-9bae-f5c205ca3b77", PaymentStatus: "paid", Gateway: "zibal", Authority: "gateway-authority", Reference: "verified-reference", Phone: "+989123456789", CustomerNote: "private customer note", Address: shop.Address{Name: "private buyer", Street: "private address"}, Quote: shop.Quote{Total: 123456, Lines: []shop.OrderLine{{Quantity: 2}, {Quantity: 3}}}}
}

func testClient(t *testing.T) *Client {
	t.Helper()
	c, err := New("http://127.0.0.1:1", "https://shop.example")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func apiResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func TestBothProvidersSendPrivateSummaryWithInlineOrderLink(t *testing.T) {
	for _, provider := range []string{"telegram", "bale"} {
		t.Run(provider, func(t *testing.T) {
			c := testClient(t)
			calls := 0
			roundTrip := roundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				host := "api.telegram.org"
				if provider == "bale" {
					host = "tapi.bale.ai"
				}
				if r.URL.Scheme != "https" || r.URL.Host != host || r.URL.Path != "/bot"+testToken+"/sendMessage" || r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
					t.Fatal("unexpected fixed Bot API destination or request format")
				}
				raw, err := io.ReadAll(r.Body)
				if err != nil {
					t.Fatal(err)
				}
				var payload struct {
					ChatID      string `json:"chat_id"`
					Text        string `json:"text"`
					ParseMode   string `json:"parse_mode"`
					ReplyMarkup struct {
						InlineKeyboard [][]inlineButton `json:"inline_keyboard"`
					} `json:"reply_markup"`
				}
				if err := json.Unmarshal(raw, &payload); err != nil {
					t.Fatal(err)
				}
				if payload.ChatID != testConfig(provider).GroupID || payload.ParseMode != "" {
					t.Fatal("chat identifier must be a precision-safe string and the message must be plain text")
				}
				for _, fragment := range []string{"پرداخت سفارش تأیید شد", "e915eec8", "۱۲٬۳۴۵٫۶ تومان", "تعداد کالا: ۵", "وضعیت پرداخت: پرداخت شده"} {
					if !strings.Contains(payload.Text, fragment) {
						t.Errorf("missing operational summary field %q", fragment)
					}
				}
				for _, secret := range []string{testToken, "+989123456789", "private buyer", "private address", "private customer note"} {
					if strings.Contains(string(raw), secret) {
						t.Fatal("notification body exposed private order data")
					}
				}
				rows := payload.ReplyMarkup.InlineKeyboard
				if len(rows) != 1 || len(rows[0]) != 1 || rows[0][0].Text != "مشاهده جزئیات سفارش" || rows[0][0].URL != "https://shop.example/seller/orders?order="+testOrder().ID {
					t.Fatal("missing inline button linking to the authenticated order detail route")
				}
				return apiResponse(http.StatusOK, `{"ok":true,"result":{"message_id":123}}`), nil
			})
			c.telegram.Transport, c.bale.Transport = roundTrip, roundTrip
			if err := c.Send(context.Background(), testConfig(provider), testOrder()); err != nil {
				t.Fatal(err)
			}
			if calls != 1 {
				t.Fatalf("sent %d messages", calls)
			}
		})
	}
}

func TestDiagnosticMessageUsesBothRealProviderContractsWithoutAnOrder(t *testing.T) {
	for _, provider := range []string{"telegram", "bale"} {
		c := testClient(t)
		calls := 0
		transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			wantHost := "api.telegram.org"
			if provider == "bale" {
				wantHost = "tapi.bale.ai"
			}
			if r.URL.Host != wantHost || r.URL.Path != "/bot"+testToken+"/sendMessage" {
				t.Fatal("wrong provider route")
			}
			var payload sendMessage
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			if payload.ChatID != testConfig(provider).GroupID || !strings.Contains(payload.Text, "پیام تست اتصال") || !strings.Contains(payload.Text, "سفارشی ثبت نشده") || !strings.Contains(payload.Text, "Own Store") || strings.Contains(payload.Text, "پرداخت سفارش تأیید شد") || strings.Contains(payload.Text, testToken) {
				t.Fatal("diagnostic looks like a paid order or leaks credentials")
			}
			if payload.ReplyMarkup.InlineKeyboard[0][0].URL != "https://shop.example/admin/integrations" {
				t.Fatal("wrong store admin link")
			}
			return apiResponse(200, `{"ok":true,"result":{"message_id":123}}`), nil
		})
		c.telegram.Transport = transport
		c.bale.Transport = transport
		config := testConfig(provider)
		config.Enabled = false
		if err := c.SendTest(t.Context(), config, "Own Store"); err != nil || calls != 1 {
			t.Fatal("could not test a saved disabled connection", err)
		}
		config.BotToken = ""
		if c.SendTest(t.Context(), config, "Own Store") == nil || calls != 1 {
			t.Fatal("sent test with incomplete credentials")
		}
	}
}

func TestBotAPIErrorsAreClassifiedWithoutSecrets(t *testing.T) {
	cases := []struct {
		name, body, header, kind string
		status                   int
		delay                    time.Duration
		permanent                bool
	}{
		{name: "HTTP unauthorized", status: 401, body: testToken, kind: "unauthorized", permanent: true},
		{name: "JSON forbidden with success HTTP", status: 200, body: `{"ok":false,"error_code":403,"description":"` + testToken + `"}`, kind: "forbidden", permanent: true},
		{name: "invalid group", status: 400, body: `{"ok":false,"error_code":400}`, kind: "invalid_request", permanent: true},
		{name: "JSON rate limit", status: 200, body: `{"ok":false,"error_code":429,"parameters":{"retry_after":87}}`, kind: "rate_limited", delay: 87 * time.Second},
		{name: "HTTP rate limit", status: 429, body: "unavailable", header: "42", kind: "rate_limited", delay: 42 * time.Second},
		{name: "bounded retry delay", status: 429, body: `{"ok":false,"parameters":{"retry_after":99999999999}}`, kind: "rate_limited", delay: 24 * time.Hour},
		{name: "default rate limit", status: 429, body: `{"ok":false}`, kind: "rate_limited", delay: time.Minute},
		{name: "provider outage", status: 503, body: testToken, kind: "service_unavailable"},
		{name: "malformed success", status: 200, body: "<html>" + testToken, kind: "invalid_response"},
		{name: "missing success result", status: 200, body: `{"ok":true}`, kind: "invalid_response"},
		{name: "negative message ID", status: 200, body: `{"ok":true,"result":{"message_id":-1}}`, kind: "invalid_response"},
		{name: "JSON error without status", status: 200, body: `{"ok":false}`, kind: "invalid_response"},
		{name: "oversized response", status: 200, body: strings.Repeat("x", responseLimit+100), kind: "invalid_response"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := testClient(t)
			c.telegram.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
				response := apiResponse(tc.status, tc.body)
				response.Header.Set("Retry-After", tc.header)
				return response, nil
			})
			err := c.Send(context.Background(), testConfig("telegram"), testOrder())
			var failure *DeliveryError
			if !errors.As(err, &failure) || failure.Code() != tc.kind || failure.RetryAfter() != tc.delay || failure.Permanent() != tc.permanent {
				t.Fatalf("unexpected sanitized failure: %#v", err)
			}
			if strings.Contains(err.Error(), testToken) || strings.Contains(err.Error(), "https://") || errors.Unwrap(err) != nil {
				t.Fatal("error leaked provider response/URL or retained an unsafe cause")
			}
		})
	}
}

func TestTransportFailuresDoNotRetainTokenBearingURL(t *testing.T) {
	c := testClient(t)
	c.telegram.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) { return nil, errors.New(r.URL.String()) })
	err := c.Send(context.Background(), testConfig("telegram"), testOrder())
	var failure *DeliveryError
	if !errors.As(err, &failure) || failure.Code() != "network" || strings.Contains(err.Error(), testToken) || errors.Unwrap(err) != nil {
		t.Fatal("unsafe network error")
	}
}

func TestRedirectsNeverForwardBotCredentials(t *testing.T) {
	c := testClient(t)
	calls := 0
	c.telegram.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		calls++
		response := apiResponse(http.StatusTemporaryRedirect, "")
		response.Header.Set("Location", "https://untrusted.example/collect")
		return response, nil
	})
	err := c.Send(context.Background(), testConfig("telegram"), testOrder())
	var failure *DeliveryError
	if !errors.As(err, &failure) || !failure.Permanent() || calls != 1 {
		t.Fatal("redirect was followed or not treated as invalid configuration")
	}
}

func TestTelegramRequiresVPNAndNeverFallsBackWhenProxyFails(t *testing.T) {
	var connects atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		connects.Add(1)
		if r.Method != http.MethodConnect || r.Host != "api.telegram.org:443" {
			t.Error("unexpected CONNECT target")
		}
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer proxy.Close()
	c, err := New(proxy.URL, "http://shop.localhost")
	if err != nil {
		t.Fatal(err)
	}
	err = c.Send(context.Background(), testConfig("telegram"), testOrder())
	var failure *DeliveryError
	if !errors.As(err, &failure) || failure.Code() != "network" || connects.Load() != 1 {
		t.Fatal("Telegram did not exclusively use the configured failing proxy")
	}
}

func TestBaleDirectTransportIgnoresProcessProxyAndClientsAreSeparate(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://unexpected-proxy.localhost:1111")
	t.Setenv("HTTPS_PROXY", "http://unexpected-proxy.localhost:1111")
	t.Setenv("ALL_PROXY", "socks5://unexpected-proxy.localhost:1111")
	c := testClient(t)
	telegram, telegramOK := c.telegram.Transport.(*http.Transport)
	bale, baleOK := c.bale.Transport.(*http.Transport)
	if !telegramOK || !baleOK || telegram == bale || telegram.Proxy != nil || bale.Proxy != nil || bale.DialContext == nil || telegram.DialContext == nil || bale.DialTLSContext != nil || telegram.DialTLSContext != nil {
		t.Fatal("provider routing must be explicit, separate, and uninstrumented with no implicit proxy or TLS bypass")
	}
	if c.telegram.Timeout > 15*time.Second || c.bale.Timeout > 15*time.Second {
		t.Fatal("provider requests are insufficiently bounded")
	}
	c.telegram.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("Bale used the Telegram/VPN client")
		return nil, nil
	})
	c.bale.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		return apiResponse(200, `{"ok":true,"result":{"message_id":9}}`), nil
	})
	if err := c.Send(context.Background(), testConfig("bale"), testOrder()); err != nil {
		t.Fatal(err)
	}
}

func TestInvalidConfigurationIsRejectedBeforeAnyNetworkRequest(t *testing.T) {
	for _, proxy := range []string{"", " ", "file:///tmp/proxy", "http://proxy.local/path"} {
		if _, err := New(proxy, "https://shop.example"); err == nil {
			t.Fatal("accepted invalid or direct Telegram proxy configuration")
		}
	}
	for _, origin := range []string{"", "https://user:password@shop.example", "https://shop.example/path", "https://shop.example?secret=value", "ftp://shop.example"} {
		if _, err := New("http://proxy.local:10809", origin); err == nil {
			t.Fatal("accepted invalid storefront origin")
		}
	}
	c := testClient(t)
	called := false
	c.telegram.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) { called = true; return apiResponse(200, `{}`), nil })
	configs := []shop.OrderNotificationSettings{testConfig("telegram"), testConfig("telegram"), testConfig("telegram"), testConfig("telegram"), testConfig("other")}
	configs[0].Enabled = false
	configs[1].BotToken = "123:secret/path"
	configs[2].GroupID = "@not-a-numeric-group"
	configs[3].GroupID = "0"
	for _, config := range configs {
		var failure *DeliveryError
		if err := c.Send(context.Background(), config, testOrder()); !errors.As(err, &failure) || failure.Code() != "configuration" || !failure.Permanent() {
			t.Fatal("invalid configuration was not rejected")
		}
	}
	if called {
		t.Fatal("invalid settings reached a provider")
	}
}

func TestUnpaidOrUnconfirmedPaymentsNeverContactEitherMessenger(t *testing.T) {
	for _, provider := range []string{"telegram", "bale"} {
		t.Run(provider, func(t *testing.T) {
			c := testClient(t)
			called := false
			transport := roundTripFunc(func(*http.Request) (*http.Response, error) {
				called = true
				return apiResponse(200, `{"ok":true,"result":{"message_id":1}}`), nil
			})
			c.telegram.Transport, c.bale.Transport = transport, transport
			orders := []shop.Order{}
			for _, status := range []string{"pending", "unpaid", "failed", "refunded", "canceled"} {
				order := testOrder()
				order.PaymentStatus = status
				orders = append(orders, order)
			}
			for _, mutate := range []func(*shop.Order){
				func(o *shop.Order) { o.Authority = "" },
				func(o *shop.Order) { o.Reference = " " },
				func(o *shop.Order) { o.Gateway = "free" },
				func(o *shop.Order) { o.Gateway = "" },
				func(o *shop.Order) { o.Quote.Total = 0 },
				func(o *shop.Order) { o.Quote.Total = -1 },
			} {
				order := testOrder()
				mutate(&order)
				orders = append(orders, order)
			}
			for _, order := range orders {
				var failure *DeliveryError
				if err := c.Send(context.Background(), testConfig(provider), order); !errors.As(err, &failure) || !failure.Permanent() {
					t.Fatal("unconfirmed payment must be rejected before sending")
				}
			}
			if called {
				t.Fatal("a messenger received an unpaid or unconfirmed order")
			}
		})
	}
}
