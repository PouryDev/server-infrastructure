package shop

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestOrderNotificationValidationAndPrivateProjections(t *testing.T) {
	valid := OrderNotificationSettings{Enabled: true, Provider: "telegram", BotToken: "123456:private_secret_abcdefghijklmnopqrstuvwxyz", GroupID: "-1001234567890"}
	if err := valid.ValidateReady(); err != nil {
		t.Fatal(err)
	}
	if err := (OrderNotificationSettings{}).ValidateReady(); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*OrderNotificationSettings){
		func(s *OrderNotificationSettings) { s.Provider = "other" },
		func(s *OrderNotificationSettings) { s.BotToken = "" },
		func(s *OrderNotificationSettings) { s.BotToken = "secret with spaces" },
		func(s *OrderNotificationSettings) { s.GroupID = "0" },
		func(s *OrderNotificationSettings) { s.GroupID = "-9223372036854775809" },
		func(s *OrderNotificationSettings) { s.GroupID = "1e10" },
		func(s *OrderNotificationSettings) { s.GroupID = "@group" },
		func(s *OrderNotificationSettings) { s.GroupID = "+1234" },
	} {
		bad := valid
		change(&bad)
		if err := bad.ValidateReady(); err == nil {
			t.Error("invalid notification settings accepted")
		}
	}
	input := valid
	input.Provider, input.GroupID = " BALE ", " -۱۰۰۱۲۳۴۵۶۷۸۹۰ "
	input = input.Normalized()
	if input.Provider != "bale" || input.GroupID != valid.GroupID {
		t.Fatal("Persian group digits/provider were not normalized")
	}
	s := Settings{OrderNotifications: valid}
	for _, public := range []Settings{s.Public(), s.Seller(), s.Storefront()} {
		raw, err := json.Marshal(public)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), "orderNotifications") || strings.Contains(string(raw), valid.BotToken) || strings.Contains(string(raw), valid.GroupID) {
			t.Fatal("notification routing leaked in public settings")
		}
	}
	admin := s.Admin()
	if !admin.OrderNotifications.Enabled || !admin.OrderNotifications.Configured || admin.OrderNotifications.GroupID != valid.GroupID || admin.OrderNotifications.BotToken != "" || admin.OrderNotifications.ClearToken {
		t.Fatal("admin redaction discarded configuration or exposed a credential")
	}
}
