package commerce

import (
	"context"
	"errors"
	"testing"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

func TestOrderNotificationSettingsPreserveMaskClearAndRole(t *testing.T) {
	s, r := merchandisingFixture()
	config := shop.OrderNotificationSettings{Enabled: true, Provider: "telegram", GroupID: "-1001234567890", BotToken: "123456:private_secret_abcdefghijklmnopqrstuvwxyz"}
	r.settings.OrderNotifications = config
	u := shop.User{ID: "admin", Role: "admin"}
	input := r.settings.Admin()
	input.OrderNotifications.GroupID = "-۱۰۰۹۸۷۶۵۴۳۲۱۰"
	if err := s.SaveSettings(context.Background(), u, input); err != nil {
		t.Fatal(err)
	}
	if r.settings.OrderNotifications.BotToken != config.BotToken || r.settings.OrderNotifications.GroupID != "-1009876543210" {
		t.Fatal("masked token was not preserved or group digits were not normalized")
	}
	input = r.settings.Seller()
	input.OrderNotifications = shop.OrderNotificationSettings{Enabled: true, Provider: "bale", GroupID: "-9000", BotToken: "777777:attacker_replacement_token"}
	if err := s.SaveSettings(context.Background(), shop.User{ID: "seller", Role: "seller"}, input); err != nil {
		t.Fatal(err)
	}
	if r.settings.OrderNotifications.BotToken != config.BotToken || r.settings.OrderNotifications.Provider != "telegram" || r.settings.OrderNotifications.GroupID != "-1009876543210" {
		t.Fatal("seller overwrote private notification settings")
	}
	input = r.settings.Admin()
	input.OrderNotifications.Provider = "bale"
	if err := s.SaveSettings(context.Background(), u, input); !errors.Is(err, shop.ErrInvalid) {
		t.Fatal("changing provider silently reused a different provider's token")
	}
	input = r.settings.Admin()
	input.OrderNotifications.Enabled, input.OrderNotifications.ClearToken = false, true
	if err := s.SaveSettings(context.Background(), u, input); err != nil {
		t.Fatal(err)
	}
	if r.settings.OrderNotifications.BotToken != "" || r.settings.OrderNotifications.Configured || r.settings.OrderNotifications.ClearToken {
		t.Fatal("explicit disabled-token removal was not persisted")
	}
	if _, err := s.OrderNotificationStatus(context.Background(), shop.User{Role: "seller"}); !errors.Is(err, shop.ErrForbidden) {
		t.Fatal("seller could access private notification delivery diagnostics")
	}
}
