package config

import (
	"strings"
	"testing"

	"github.com/PouryDev/server-infrastructure/gokit/vpn"
)

func TestOrderNotificationsAlwaysConfigureSharedVPN(t *testing.T) {
	t.Setenv("STORE_ORIGIN", "https://shop.example.test")
	t.Setenv("STORE_SECRET", "01234567890123456789012345678901")
	t.Setenv("STORE_INSTANCE", "shop")
	t.Setenv("DATABASE_URL", "postgres://example")
	t.Setenv("STORE_DEMO", "false")
	t.Setenv("STORE_AUTH_MOCK", "false")
	for _, proxy := range []string{"", "http://shared-proxy:10809", "socks5://shared-proxy:10808"} {
		t.Setenv("SHARED_VPN_PROXY_URL", proxy)
		c, err := Load()
		want := proxy
		if want == "" {
			want = vpn.DefaultURL
		}
		if err != nil || c.SharedVPNProxyURL != want {
			t.Fatal("shared VPN configuration was not retained")
		}
	}
	t.Setenv("SHARED_VPN_PROXY_URL", "invalid://private:secret@proxy")
	if _, err := Load(); err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatal("invalid proxy must fail without exposing credentials")
	}
}
