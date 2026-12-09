package commerce

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/PouryDev/storefront/internal/domain/shop"
	"strings"
	"testing"
	"time"
)

type notificationTestRepo struct {
	Repository
	settings         shop.Settings
	allowed          bool
	attempts, audits int
}

func (r *notificationTestRepo) Settings(context.Context, bool) (shop.Settings, error) {
	return r.settings, nil
}
func (r *notificationTestRepo) Allow(_ context.Context, key string, max int, window time.Duration) (bool, error) {
	r.attempts++
	return r.allowed && key == "order-notification-test" && max == 3 && window == time.Minute, nil
}
func (r *notificationTestRepo) Audit(context.Context, string, string, string) error {
	r.audits++
	return nil
}

type notificationTestSender func(context.Context, shop.OrderNotificationSettings, string) error

func (f notificationTestSender) SendTest(c context.Context, s shop.OrderNotificationSettings, n string) error {
	return f(c, s, n)
}

func TestNotificationTestUsesSavedConnectionWithoutEnablingOrders(t *testing.T) {
	for _, provider := range []string{"telegram", "bale"} {
		r := &notificationTestRepo{allowed: true, settings: shop.Settings{Name: "Own Store", OrderNotifications: shop.OrderNotificationSettings{Provider: provider, GroupID: "-100123", BotToken: "123456:private_bot_token_abcdef"}}}
		s := New(r, nil, "https://shop.example")
		calls := 0
		s.NotificationTester = notificationTestSender(func(ctx context.Context, c shop.OrderNotificationSettings, name string) error {
			calls++
			if c.Provider != provider || c.BotToken != r.settings.OrderNotifications.BotToken || c.GroupID != "-100123" || name != "Own Store" {
				t.Fatal("did not use saved store connection")
			}
			if _, ok := ctx.Deadline(); !ok {
				t.Fatal("unbounded test send")
			}
			return nil
		})
		for _, role := range []string{"customer", "seller"} {
			if _, e := s.TestOrderNotification(t.Context(), shop.User{Role: role}); !errors.Is(e, shop.ErrForbidden) {
				t.Fatal("non-admin could send test")
			}
		}
		if r.attempts != 0 || calls != 0 {
			t.Fatal("forbidden test had side effects")
		}
		result, e := s.TestOrderNotification(t.Context(), shop.User{ID: "a", Role: "admin"})
		if e != nil || !result.Sent || result.Provider != provider || calls != 1 || r.audits != 1 {
			t.Fatal("test send not confirmed", result, e)
		}
		if r.settings.OrderNotifications.Enabled {
			t.Fatal("test enabled automatic order messages")
		}
		r.allowed = false
		result, e = s.TestOrderNotification(t.Context(), shop.User{Role: "admin"})
		if e != nil || result.Sent || result.ErrorCode != "rate_limited" || calls != 1 {
			t.Fatal("rate limit did not prevent send")
		}
	}
}

func TestNotificationTestNeverExposesProviderSecrets(t *testing.T) {
	r := &notificationTestRepo{allowed: true, settings: shop.Settings{OrderNotifications: shop.OrderNotificationSettings{Provider: "bale", GroupID: "-100123", BotToken: "123456:private_bot_token_abcdef"}}}
	s := New(r, nil, "https://shop.example")
	s.NotificationTester = notificationTestSender(func(context.Context, shop.OrderNotificationSettings, string) error {
		return errors.New("https://provider/bot" + r.settings.OrderNotifications.BotToken)
	})
	result, e := s.TestOrderNotification(t.Context(), shop.User{Role: "admin"})
	raw, _ := json.Marshal(result)
	if e != nil || result.Sent || result.ErrorCode != "unknown" || strings.Contains(string(raw), r.settings.OrderNotifications.BotToken) {
		t.Fatal("unsafe/false-positive result", result, e)
	}
	r.settings.OrderNotifications.BotToken = ""
	if _, e = s.TestOrderNotification(t.Context(), shop.User{Role: "admin"}); !errors.Is(e, shop.ErrInvalid) {
		t.Fatal("incomplete saved connection accepted")
	}
}
