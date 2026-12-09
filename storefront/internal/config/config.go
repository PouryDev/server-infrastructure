// Package config validates environment-only instance configuration.
package config

import (
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/PouryDev/server-infrastructure/gokit/vpn"
)

type Config struct {
	Favicon             string
	SharedVPNProxyURL   string
	GapchiSecret        string
	GapchiCommerceToken string
	RedisURL            string
	RedisPrefix         string

	DatabaseURL, Origin, Secret, Uploads, Instance, OwnerPhone, OwnerPassword, AdminPhone, AdminPassword, SMSKey, SMSTemplate string
	Demo                                                                                                                      bool
	OTPMock                                                                                                                   bool
}

func Load() (Config, error) {
	c := Config{GapchiSecret: os.Getenv("GAPCHI_IDENTITY_SECRET"), DatabaseURL: os.Getenv("DATABASE_URL"), Origin: os.Getenv("STORE_ORIGIN"), Secret: os.Getenv("STORE_SECRET"), Uploads: os.Getenv("STORE_UPLOADS"), Instance: os.Getenv("STORE_INSTANCE"), OwnerPhone: os.Getenv("STORE_OWNER_PHONE"), OwnerPassword: os.Getenv("STORE_OWNER_PASSWORD"), AdminPhone: os.Getenv("STORE_ADMIN_PHONE"), AdminPassword: os.Getenv("STORE_ADMIN_PASSWORD"), SMSKey: os.Getenv("KAVENEGAR_API_KEY"), SMSTemplate: os.Getenv("KAVENEGAR_TEMPLATE"), Demo: os.Getenv("STORE_DEMO") == "true"}
	c.Favicon = strings.TrimSpace(os.Getenv("STORE_FAVICON"))
	c.GapchiCommerceToken = strings.TrimSpace(os.Getenv("GAPCHI_COMMERCE_TOKEN"))
	if c.GapchiCommerceToken != "" && len(c.GapchiCommerceToken) < 32 {
		return c, fmt.Errorf("GAPCHI_COMMERCE_TOKEN must contain at least 32 characters")
	}
	c.RedisURL, c.RedisPrefix = os.Getenv("REDIS_URL"), os.Getenv("REDIS_KEY_PREFIX")
	c.SharedVPNProxyURL = strings.TrimSpace(os.Getenv("SHARED_VPN_PROXY_URL"))
	if c.SharedVPNProxyURL == "" {
		c.SharedVPNProxyURL = vpn.DefaultURL
	}
	if _, err := vpn.Dialer(c.SharedVPNProxyURL, 10*time.Second); err != nil {
		return c, fmt.Errorf("SHARED_VPN_PROXY_URL must identify the shared HTTP(S) CONNECT or SOCKS5 proxy")
	}
	c.OTPMock = c.Demo
	if raw, ok := os.LookupEnv("STORE_AUTH_MOCK"); ok {
		if raw != "true" && raw != "false" {
			return c, fmt.Errorf("STORE_AUTH_MOCK must be true or false")
		}
		c.OTPMock = raw == "true"
	}
	u, e := url.Parse(c.Origin)
	if e != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.Path != "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return c, fmt.Errorf("STORE_ORIGIN must be an exact HTTP(S) origin")
	}
	if c.Demo && !strings.HasSuffix(u.Hostname(), ".localhost") {
		return c, fmt.Errorf("STORE_DEMO is restricted to .localhost")
	}
	if c.OTPMock && !strings.HasSuffix(u.Hostname(), ".localhost") {
		return c, fmt.Errorf("STORE_AUTH_MOCK is restricted to .localhost")
	}
	if c.DatabaseURL == "" || len(c.Secret) < 32 || c.Instance == "" {
		return c, fmt.Errorf("DATABASE_URL, STORE_INSTANCE and STORE_SECRET (32+ chars) are required")
	}
	if c.Uploads == "" {
		c.Uploads = "/data/uploads"
	}
	return c, nil
}
