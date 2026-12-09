// Package ordernotify sends owner order notifications through fixed Bot API
// endpoints. Telegram always uses the shared VPN; Bale uses explicit direct
// egress. Neither route reads process-wide proxy variables.
package ordernotify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PouryDev/server-infrastructure/gokit/vpn"
	"github.com/PouryDev/storefront/internal/domain/shop"
)

const responseLimit = 64 << 10

var orderIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`)

// DeliveryError exposes only a bounded classification and retry guidance.
// Provider response descriptions and transport errors may contain the bot token,
// so they are deliberately neither retained nor unwrapped.
type DeliveryError struct {
	Kind  string
	After time.Duration
	Fatal bool
}

func (e *DeliveryError) Error() string             { return "order notification: " + e.Kind }
func (e *DeliveryError) Code() string              { return e.Kind }
func (e *DeliveryError) RetryAfter() time.Duration { return e.After }
func (e *DeliveryError) Permanent() bool           { return e.Fatal }

type Client struct {
	telegram *http.Client
	bale     *http.Client
	origin   string
}

// New requires an explicit, nonempty shared VPN URL. It cannot silently select
// the VPN helper's direct mode for Telegram. Callers normally supply
// SHARED_VPN_PROXY_URL, defaulting to vpn.DefaultURL.
func New(proxyURL, origin string) (*Client, error) {
	if strings.TrimSpace(proxyURL) == "" {
		return nil, &DeliveryError{Kind: "configuration", Fatal: true}
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return nil, &DeliveryError{Kind: "configuration", Fatal: true}
	}
	tunnel, err := vpn.Dialer(proxyURL, 8*time.Second)
	if err != nil {
		return nil, &DeliveryError{Kind: "configuration", Fatal: true}
	}
	direct, err := vpn.Dialer("", 8*time.Second)
	if err != nil {
		return nil, &DeliveryError{Kind: "configuration", Fatal: true}
	}
	client := func(dial vpn.DialFunc) *http.Client {
		transport := vpn.Transport(nil, dial)
		transport.ResponseHeaderTimeout = 10 * time.Second
		transport.TLSHandshakeTimeout = 8 * time.Second
		transport.MaxIdleConns = 4
		transport.MaxIdleConnsPerHost = 2
		transport.IdleConnTimeout = 30 * time.Second
		return &http.Client{Transport: transport, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	// Do not instrument the token-bearing Bot API URL with an HTTP tracing
	// transport. The worker records only bounded provider/result attributes.
	return &Client{telegram: client(tunnel), bale: client(direct), origin: origin}, nil
}

type inlineButton struct {
	Text string `json:"text"`
	URL  string `json:"url"`
}
type sendMessage struct {
	ChatID      string `json:"chat_id"`
	Text        string `json:"text"`
	ReplyMarkup struct {
		InlineKeyboard [][]inlineButton `json:"inline_keyboard"`
	} `json:"reply_markup"`
}

func (c *Client) Send(ctx context.Context, config shop.OrderNotificationSettings, order shop.Order) error {
	config = config.Normalized()
	if !config.Enabled || config.ValidateReady() != nil || !orderIDPattern.MatchString(order.ID) || !shop.PaidOrderNotificationEligible(order) {
		return &DeliveryError{Kind: "configuration", Fatal: true}
	}
	quantity := int64(0)
	for _, line := range order.Quote.Lines {
		if line.Quantity > 0 {
			quantity += int64(line.Quantity)
		}
	}
	id := order.ID
	if len(id) > 8 {
		id = id[:8]
	}
	// The group receives only an order reference and operational summary.
	// Customer identity, address, phone and notes stay behind panel login.
	payload := sendMessage{ChatID: config.GroupID, Text: fmt.Sprintf("پرداخت سفارش تأیید شد\nشماره سفارش: %s\nمبلغ سفارش: %s تومان\nتعداد کالا: %s\nوضعیت پرداخت: پرداخت شده", id, toman(order.Quote.Total), digits(strconv.FormatInt(quantity, 10)))}
	payload.ReplyMarkup.InlineKeyboard = [][]inlineButton{{{Text: "مشاهده جزئیات سفارش", URL: c.origin + "/seller/orders?order=" + url.QueryEscape(order.ID)}}}
	return c.send(ctx, config, payload)
}

// SendTest sends a distinct diagnostic message, never a simulated paid order.
func (c *Client) SendTest(ctx context.Context, config shop.OrderNotificationSettings, name string) error {
	config = config.Normalized()
	config.Enabled = true
	if config.ValidateReady() != nil {
		return &DeliveryError{Kind: "configuration", Fatal: true}
	}
	payload := sendMessage{ChatID: config.GroupID, Text: fmt.Sprintf("🧪 پیام تست اتصال\nفروشگاه: %s\nاین پیام آزمایشی است و سفارشی ثبت نشده است.\nنشانی فروشگاه: %s", name, c.origin)}
	payload.ReplyMarkup.InlineKeyboard = [][]inlineButton{{{Text: "پنل مدیریت فروشگاه", URL: c.origin + "/admin/integrations"}}}
	return c.send(ctx, config, payload)
}

func (c *Client) send(ctx context.Context, config shop.OrderNotificationSettings, payload sendMessage) error {
	var client *http.Client
	var endpoint string
	switch config.Provider {
	case "telegram":
		client, endpoint = c.telegram, "https://api.telegram.org/bot"
	case "bale":
		client, endpoint = c.bale, "https://tapi.bale.ai/bot"
	default:
		return &DeliveryError{Kind: "configuration", Fatal: true}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return &DeliveryError{Kind: "configuration", Fatal: true}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint+config.BotToken+"/sendMessage", bytes.NewReader(body))
	if err != nil {
		return &DeliveryError{Kind: "configuration", Fatal: true}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	response, err := client.Do(req)
	if err != nil {
		return &DeliveryError{Kind: "network"}
	}
	defer func() { _ = response.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(response.Body, responseLimit+1))
	if err != nil {
		return &DeliveryError{Kind: "network"}
	}
	var result struct {
		OK        bool `json:"ok"`
		ErrorCode int  `json:"error_code"`
		Result    struct {
			MessageID *int64 `json:"message_id"`
		} `json:"result"`
		Parameters struct {
			RetryAfter int64 `json:"retry_after"`
		} `json:"parameters"`
	}
	decoded := len(raw) <= responseLimit && json.Unmarshal(raw, &result) == nil
	if response.StatusCode >= 200 && response.StatusCode < 300 && decoded && result.OK && result.Result.MessageID != nil && *result.Result.MessageID >= 0 {
		return nil
	}
	statusCode := response.StatusCode
	if decoded && !result.OK && result.ErrorCode >= 400 && result.ErrorCode < 600 {
		statusCode = result.ErrorCode
	}
	return deliveryFailure(statusCode, result.Parameters.RetryAfter, response.Header.Get("Retry-After"))
}

func deliveryFailure(status int, retrySeconds int64, retryHeader string) error {
	switch {
	case status == http.StatusTooManyRequests:
		if retrySeconds <= 0 {
			retrySeconds, _ = strconv.ParseInt(retryHeader, 10, 64)
		}
		if retrySeconds <= 0 {
			retrySeconds = 60
		}
		return &DeliveryError{Kind: "rate_limited", After: time.Duration(min(retrySeconds, 86400)) * time.Second}
	case status == http.StatusUnauthorized:
		return &DeliveryError{Kind: "unauthorized", Fatal: true}
	case status == http.StatusForbidden:
		return &DeliveryError{Kind: "forbidden", Fatal: true}
	case status >= 500:
		return &DeliveryError{Kind: "service_unavailable"}
	case status >= 300 && status < 500:
		return &DeliveryError{Kind: "invalid_request", Fatal: true}
	default:
		return &DeliveryError{Kind: "invalid_response"}
	}
}

func toman(irr int64) string {
	whole := strconv.FormatInt(irr/10, 10)
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "٬" + whole[i:]
	}
	if remainder := irr % 10; remainder != 0 {
		whole += "٫" + strconv.FormatInt(remainder, 10)
	}
	return digits(whole)
}

func digits(value string) string {
	return strings.NewReplacer("0", "۰", "1", "۱", "2", "۲", "3", "۳", "4", "۴", "5", "۵", "6", "۶", "7", "۷", "8", "۸", "9", "۹").Replace(value)
}
