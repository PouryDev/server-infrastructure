package shop

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestShopperAndSellerConfigurationDoNotLeakSecrets(t *testing.T) {
	s := Settings{GapchiURL: "https://chat.example/widget", GapchiChannel: "channel", Modules: map[string]bool{}, Gateways: []Gateway{{ID: "zibal", Credential: "private-merchant", Enabled: true}}, Torob: TorobSettings{WebhookToken: "private-torob"}, SnappShop: MarketplaceSettings{Token: "private-snappshop"}}
	s.GapchiIdentitySecret = "private-gapchi"
	for _, view := range []Settings{s.Public(), s.Storefront(), s.Seller()} {
		b, _ := json.Marshal(view)
		for _, secret := range []string{"private-merchant", "private-torob", "private-snappshop", "private-gapchi"} {
			if strings.Contains(string(b), secret) {
				t.Fatalf("configuration leaked a secret")
			}
		}
	}
	if s.Seller().GapchiURL != "" || len(s.Seller().Gateways) != 0 || s.Storefront().GapchiURL != "" {
		t.Fatal("private or disabled support configuration visible")
	}
	if s.Storefront().Theme.Primary != "#00bf6f" {
		t.Fatal("missing default brand color")
	}
}

func TestPublicCollectionsHideDraftsAndRespectModule(t *testing.T) {
	s := Settings{Modules: map[string]bool{"collections": true}, Collections: []Collection{{ID: "draft", Active: false}, {ID: "later", Active: true, Position: 2}, {ID: "first", Active: true, Position: 1}}}
	items := s.PublicCollections()
	if len(items) != 2 || items[0].ID != "first" || items[0].ProductIDs == nil {
		t.Fatalf("unexpected public collections: %+v", items)
	}
	s.Modules["collections"] = false
	if items = s.PublicCollections(); items == nil || len(items) != 0 {
		t.Fatal("disabled collections must be empty array")
	}
}

func TestLegacySettingsDecodeIntoSingleTemplate(t *testing.T) {
	var s Settings
	err := json.Unmarshal([]byte(`{"theme":"atelier","collections":[{"id":"Winter_Style","name":"زمستان","enabled":true,"productIds":["coat"]}]}`), &s)
	if err != nil || s.Theme.Defaults().Primary != "#00bf6f" || len(s.Collections) != 1 || s.Collections[0].Slug != "winter-style" || !s.Collections[0].Active {
		t.Fatalf("legacy decode failed: %+v %v", s, err)
	}
	if err = s.Collections[0].Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestJemehTemplateKeepsItsIdentityAndOwnDefaults(t *testing.T) {
	theme := (Theme{Template: "jemeh-shop"}).Defaults()
	if theme.Mode != "dark" || theme.Primary != "#bf224a" || theme.Accent != "#fb7185" || theme.Validate() != nil {
		t.Fatal(theme)
	}
	raw, err := json.Marshal(theme)
	if err != nil {
		t.Fatal(err)
	}
	var restored Theme
	if err = json.Unmarshal(raw, &restored); err != nil || restored.Template != "jemeh-shop" {
		t.Fatal(restored, err)
	}
	if (Theme{Template: "not-installed"}).Validate() == nil {
		t.Fatal("unknown template accepted")
	}
	if classic := (Theme{}).Defaults(); classic.Primary != "#00bf6f" || classic.Mode != "light" {
		t.Fatal("classic theme changed", classic)
	}
}

func TestUlduzThemeDefaultsAndRoundTrip(t *testing.T) {
	theme := (Theme{Template: "ulduz-gallery"}).Defaults()
	if theme.Mode != "light" || theme.Primary != "#7b243c" || theme.Accent != "#a66b4f" || theme.Validate() != nil {
		t.Fatal(theme)
	}
	raw, err := json.Marshal(theme)
	if err != nil {
		t.Fatal(err)
	}
	var restored Theme
	if err := json.Unmarshal(raw, &restored); err != nil || restored != theme {
		t.Fatalf("round trip: %+v, %v", restored, err)
	}
	custom := (Theme{Template: "ulduz-gallery", Primary: "#654321", Accent: "#abcdef"}).Defaults()
	if custom.Primary != "#654321" || custom.Accent != "#abcdef" {
		t.Fatal("merchant colors overwritten")
	}
}
