package web

import (
	"context"
	"encoding/json"
	"github.com/PouryDev/storefront/internal/usecase/commerce"
	"github.com/PouryDev/storefront/internal/usecase/identity"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

func TestNotificationStatusAndConfigurationAdministratorBoundary(t *testing.T) {
	config := shop.OrderNotificationSettings{Enabled: true, Provider: "bale", GroupID: "-1001234567890", BotToken: "123456:private_notification_secret_abcdefgh"}
	h := storefrontFixture(&serviceFixture{settings: shop.Settings{Name: "Store", OrderNotifications: config}})
	for _, path := range []string{"/api/admin/settings", "/api/admin/order-notifications/status"} {
		for session, want := range map[string]int{"": http.StatusUnauthorized, "a": http.StatusForbidden, "b": http.StatusForbidden, "c": http.StatusOK} {
			w := request(t, h, http.MethodGet, path, session)
			if w.Code != want {
				t.Errorf("%s session %s returned %d want %d", path, session, w.Code, want)
			}
			if strings.Contains(w.Body.String(), config.BotToken) {
				t.Fatal("admin response leaked raw bot token")
			}
			if path == "/api/admin/order-notifications/status" && strings.Contains(w.Body.String(), config.GroupID) {
				t.Fatal("status response leaked group routing")
			}
		}
	}
	w := request(t, h, http.MethodGet, "/api/admin/settings", "c")
	var result shop.Settings
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.OrderNotifications.GroupID != config.GroupID || !result.OrderNotifications.Configured || result.OrderNotifications.BotToken != "" {
		t.Fatal("administrator cannot edit masked integration")
	}
	w = request(t, h, http.MethodGet, "/api/storefront", "")
	if strings.Contains(w.Body.String(), "orderNotifications") || strings.Contains(w.Body.String(), config.BotToken) || strings.Contains(w.Body.String(), config.GroupID) {
		t.Fatal("public storefront exposed notification integration")
	}
}

type notificationHTTPRepo struct{ *serviceFixture }

func (*notificationHTTPRepo) Allow(context.Context, string, int, time.Duration) (bool, error) {
	return true, nil
}

type notificationHTTPSender struct{ calls int }

func (s *notificationHTTPSender) SendTest(context.Context, shop.OrderNotificationSettings, string) error {
	s.calls++
	return nil
}
func TestNotificationTestRequiresAdminCSRFAndStoredRouting(t *testing.T) {
	repo := &notificationHTTPRepo{&serviceFixture{settings: shop.Settings{Name: "Store", OrderNotifications: shop.OrderNotificationSettings{Provider: "bale", GroupID: "-1234", BotToken: "123456:private_notification_secret_abcdefgh"}}}}
	app := commerce.New(repo, nil, fixtureOrigin)
	sender := &notificationHTTPSender{}
	app.NotificationTester = sender
	server := New(Server{Origin: fixtureOrigin, App: app, Auth: &identity.Service{Repo: adminSessionFixture{}}})
	mux := http.NewServeMux()
	server.storefrontRoutes(mux)
	for _, tc := range []struct {
		session, csrf, body string
		status              int
	}{{"", "test-csrf", "{}", 401}, {"a", "test-csrf", "{}", 403}, {"b", "test-csrf", "{}", 403}, {"c", "", "{}", 403}, {"c", "test-csrf", `{"groupId":"-999"}`, 400}, {"c", "test-csrf", "{}", 200}} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, fixtureOrigin+"/api/admin/order-notifications/test", strings.NewReader(tc.body))
		if tc.session != "" {
			req.AddCookie(&http.Cookie{Name: "shop_session", Value: strings.Repeat(tc.session, 64)})
		}
		req.Header.Set("Origin", fixtureOrigin)
		req.Header.Set("X-CSRF-Token", tc.csrf)
		out := httptest.NewRecorder()
		mux.ServeHTTP(out, req)
		if out.Code != tc.status {
			t.Fatalf("unexpected test boundary status: %d want %d: %s", out.Code, tc.status, out.Body.String())
		}
		if strings.Contains(out.Body.String(), "private_notification") || strings.Contains(out.Body.String(), "-1234") {
			t.Fatal("test response leaks saved routing")
		}
	}
	if sender.calls != 1 {
		t.Fatalf("unexpected test send count %d", sender.calls)
	}
}
