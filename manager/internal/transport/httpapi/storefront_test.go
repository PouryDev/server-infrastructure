package httpapi

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/PouryDev/server-infrastructure/manager/internal/adapters/sqlite"
	"github.com/PouryDev/server-infrastructure/manager/internal/application"
	"github.com/PouryDev/server-infrastructure/manager/internal/domain"
)

type storefrontCatalogRunner struct{ created []domain.StorefrontSpec }

func (*storefrontCatalogRunner) Catalog(context.Context) (domain.StorefrontCatalog, error) {
	return domain.StorefrontCatalog{
		Images: []string{"storefront-api:test-sha"},
	}, nil
}

func (runner *storefrontCatalogRunner) Create(_ context.Context, spec domain.StorefrontSpec) (domain.StorefrontJob, error) {
	runner.created = append(runner.created, spec)
	return domain.StorefrontJob{ID: spec.Key, Name: spec.Name, Status: "queued"}, nil
}

func TestStorefrontCatalogContainsProvisioningData(t *testing.T) {
	handler, _ := newConfiguredServer(t, func(server *Server, repo *sqlite.Repository) {
		server.Storefront = &application.Storefront{Runner: &storefrontCatalogRunner{}, Repo: repo}
	})
	login := call(handler, "POST", "/api/login", `{"username":"admin","password":"test-password"}`, nil, "", "http://manager.localhost")
	if login.Code != 200 {
		t.Fatal(login.Body.String())
	}
	catalog := call(handler, "GET", "/api/storefront/catalog", "", login.Result().Cookies()[0], "", "")
	if catalog.Code != 200 {
		t.Fatalf("catalog %d: %s", catalog.Code, catalog.Body)
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(catalog.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload) != 3 || payload["images"] == nil || payload["modules"] == nil || payload["jobs"] == nil {
		t.Fatalf("unexpected catalog fields: %s", catalog.Body)
	}
	policy := catalog.Header().Get("Content-Security-Policy")
	if !strings.Contains(policy, "connect-src 'self'; frame-ancestors 'none';") || strings.Contains(policy, "shoptest") {
		t.Fatalf("unexpected manager policy: %q", policy)
	}
}

func TestStorefrontCreateForDemoAndLive(t *testing.T) {
	runner := &storefrontCatalogRunner{}
	handler, _ := newConfiguredServer(t, func(server *Server, repo *sqlite.Repository) {
		server.Storefront = &application.Storefront{Runner: runner, Repo: repo}
	})
	const managerOrigin = "http://manager.localhost"
	login := call(handler, "POST", "/api/login", `{"username":"admin","password":"test-password"}`, nil, "", managerOrigin)
	if login.Code != 200 {
		t.Fatal(login.Body.String())
	}
	var session struct{ CSRF string }
	if err := json.Unmarshal(login.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []struct {
		demo           bool
		domain, smsKey string
		smsTemplate    string
	}{
		{true, "sample-store.localhost", "", ""},
		{false, "sample-store.example.ir", "test-sms-key", "test-otp"},
	} {
		spec := domain.StorefrontSpec{
			Key: "12345678-1234-1234-1234-123456789012", Name: "sample-store",
			Domain: mode.domain, Title: "Sample Store",
			OwnerPhone: "+989121234567", AdminPhone: "+989121234568", Image: "storefront-api:test-sha",
			Demo: mode.demo, SMSKey: mode.smsKey, SMSTemplate: mode.smsTemplate,
		}
		body, err := json.Marshal(spec)
		if err != nil {
			t.Fatal(err)
		}
		cookie := login.Result().Cookies()[0]
		if res := call(handler, "POST", "/api/storefront/create", string(body), cookie, "", managerOrigin); res.Code != 403 {
			t.Fatalf("create without CSRF: %d, %s", res.Code, res.Body)
		}
		for _, option := range []string{`"theme":"atelier"`, `"accent":"#855137"`} {
			legacyBody := strings.TrimSuffix(string(body), "}") + "," + option + "}"
			if res := call(handler, "POST", "/api/storefront/create", legacyBody, cookie, session.CSRF, managerOrigin); res.Code != 400 {
				t.Fatalf("obsolete provision option accepted: %d, %s", res.Code, res.Body)
			}
		}
		res := call(handler, "POST", "/api/storefront/create", string(body), cookie, session.CSRF, managerOrigin)
		if res.Code != 202 || strings.Contains(res.Body.String(), "test-sms-key") {
			t.Fatalf("create demo=%t: %d, %s", mode.demo, res.Code, res.Body)
		}
		got := runner.created[len(runner.created)-1]
		if got.Demo != spec.Demo || got.Domain != spec.Domain || got.SMSKey != spec.SMSKey || got.SMSTemplate != spec.SMSTemplate {
			t.Fatalf("runner received wrong values for demo=%t", mode.demo)
		}
	}
	if len(runner.created) != 2 {
		t.Fatalf("runner received %d create requests", len(runner.created))
	}
}
