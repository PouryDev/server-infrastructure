package shop

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// OrderNotificationSettings is private infrastructure configuration. BotToken
// is encrypted by persistence and never returned by the administrative API.
type OrderNotificationSettings struct {
	Enabled    bool   `json:"enabled"`
	Provider   string `json:"provider"`
	BotToken   string `json:"botToken,omitempty"`
	GroupID    string `json:"groupId"`
	Configured bool   `json:"configured"`
	ClearToken bool   `json:"clearToken,omitempty"`
}

var botTokenRE = regexp.MustCompile(`^[0-9]{1,20}:[A-Za-z0-9_-]{10,200}$`)

func (s OrderNotificationSettings) Normalized() OrderNotificationSettings {
	s.Provider = strings.ToLower(strings.TrimSpace(s.Provider))
	s.BotToken = strings.TrimSpace(s.BotToken)
	s.GroupID = strings.TrimSpace(strings.NewReplacer("۰", "0", "۱", "1", "۲", "2", "۳", "3", "۴", "4", "۵", "5", "۶", "6", "۷", "7", "۸", "8", "۹", "9", "٠", "0", "١", "1", "٢", "2", "٣", "3", "٤", "4", "٥", "5", "٦", "6", "٧", "7", "٨", "8", "٩", "9").Replace(s.GroupID))
	return s
}

// Validate accepts an empty token in a redacted settings update; ValidateReady
// is called after resolving preservation/deletion against the stored value.
func (s OrderNotificationSettings) Validate() error {
	s = s.Normalized()
	if s.Provider != "" && s.Provider != "telegram" && s.Provider != "bale" {
		return fmt.Errorf("%w: پیام‌رسان اعلان سفارش را انتخاب کنید", ErrInvalid)
	}
	if s.BotToken != "" && !botTokenRE.MatchString(s.BotToken) {
		return fmt.Errorf("%w: توکن بات معتبر نیست", ErrInvalid)
	}
	if s.GroupID != "" {
		n, err := strconv.ParseInt(s.GroupID, 10, 64)
		if err != nil || n == 0 || strconv.FormatInt(n, 10) != s.GroupID {
			return fmt.Errorf("%w: شناسه عددی گروه را وارد کنید", ErrInvalid)
		}
	}
	return nil
}

func (s OrderNotificationSettings) ValidateReady() error {
	if err := s.Validate(); err != nil {
		return err
	}
	if s.Enabled && (s.Provider == "" || s.GroupID == "" || s.BotToken == "") {
		return fmt.Errorf("%w: برای فعال‌سازی اعلان، پیام‌رسان، توکن بات و شناسه گروه لازم است", ErrInvalid)
	}
	return nil
}

// Admin retains routing for editing while redacting every credential.
func (s Settings) Admin() Settings {
	private := s.OrderNotifications
	s = s.Public()
	private.Configured = private.BotToken != ""
	private.BotToken, private.ClearToken = "", false
	s.OrderNotifications = private
	return s
}

type OrderNotificationEvent struct {
	ID       string
	Order    Order
	Config   OrderNotificationSettings
	Lease    string
	Attempts int
}

type OrderNotificationStatus struct {
	Pending       int        `json:"pending"`
	Failed        int        `json:"failed"`
	Sent          int        `json:"sent"`
	LastSentAt    *time.Time `json:"lastSentAt,omitempty"`
	LastErrorCode string     `json:"lastErrorCode,omitempty"`
}

// NotificationErrorCode bounds persisted diagnostics; provider descriptions,
// request URLs and tokens must never become logs, metrics or API messages.
func NotificationErrorCode(code string) string {
	switch code {
	case "configuration", "network", "rate_limited", "unauthorized", "forbidden", "invalid_request", "service_unavailable", "invalid_response":
		return code
	default:
		return "unknown"
	}
}
