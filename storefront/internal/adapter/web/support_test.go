package web

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/PouryDev/storefront/internal/usecase/commerce"
)

func TestGapchiIdentityMatchesWidgetContractAndBoundsIdentifiers(t *testing.T) {
	repo := &serviceFixture{settings: shop.Settings{Modules: map[string]bool{"support": true}, GapchiURL: "https://chat.example", GapchiChannel: "my-store"}}
	repo.settings.GapchiIdentitySecret = "test-identity-key"
	s := New(Server{App: commerce.New(repo, nil, fixtureOrigin), Origin: "https://" + strings.Repeat("long-store", 12) + ".example", GapchiSecret: "fallback-must-not-be-used"})
	w := httptest.NewRecorder()
	s.supportIdentity(w, httptest.NewRequestWithContext(t.Context(), "GET", fixtureOrigin+"/api/support/identity", nil), shop.User{ID: "customer-1", Name: strings.Repeat("م", 110), Phone: "+989121234567"})
	var got struct {
		ExternalID string `json:"external_id"`
		Name       string `json:"name"`
		Locale     string `json:"locale"`
		Timestamp  int64  `json:"timestamp"`
		Signature  string `json:"signature"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil {
		t.Fatalf("identity response %d %s", w.Code, w.Body.String())
	}
	if len(got.ExternalID) > 100 || len([]rune(got.Name)) > 100 || got.Locale != "fa" {
		t.Fatal("identity exceeds Gapchi session field limits")
	}
	mac := hmac.New(sha256.New, []byte("test-identity-key"))
	_, _ = fmt.Fprintf(mac, "my-store:%s:%d", got.ExternalID, got.Timestamp)
	if got.Signature != hex.EncodeToString(mac.Sum(nil)) {
		t.Fatal("identity signature differs from Gapchi widget service contract")
	}
	if strings.Contains(w.Body.String(), "test-identity-key") {
		t.Fatal("signing key disclosed")
	}
}
