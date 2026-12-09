package config

import "testing"

func TestPasswordOnlyConfigurationDoesNotRequireSMS(t *testing.T) {
	t.Setenv("STORE_ORIGIN", "https://shop.example.test")
	t.Setenv("STORE_SECRET", "01234567890123456789012345678901")
	t.Setenv("STORE_INSTANCE", "shop")
	t.Setenv("DATABASE_URL", "postgres://example")
	t.Setenv("STORE_DEMO", "false")
	t.Setenv("STORE_AUTH_MOCK", "false")
	t.Setenv("KAVENEGAR_API_KEY", "")
	t.Setenv("KAVENEGAR_TEMPLATE", "")
	config, err := Load()
	if err != nil || config.OTPMock {
		t.Fatal(config, err)
	}
	t.Setenv("STORE_AUTH_MOCK", "true")
	if _, err = Load(); err == nil {
		t.Fatal("public mock auth accepted")
	}
	t.Setenv("STORE_ORIGIN", "http://shop.localhost")
	config, err = Load()
	if err != nil || !config.OTPMock {
		t.Fatal(config, err)
	}
}
