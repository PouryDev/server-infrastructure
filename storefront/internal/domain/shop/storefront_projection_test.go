package shop

import "testing"

func TestPublicStorefrontRedactionPreservesProjectedGatewayLabels(t *testing.T) {
	settings := Settings{Name: "store", Gateways: []Gateway{{ID: "zibal", Name: "زیبال", Enabled: true, Credential: "private"}, {ID: "disabled", Enabled: false, Credential: "private"}, {ID: "empty", Enabled: true}}}
	for range 3 {
		settings = settings.Storefront()
		if len(settings.Gateways) != 1 || settings.Gateways[0].ID != "zibal" || !settings.Gateways[0].Configured || settings.Gateways[0].Credential != "" {
			t.Fatalf("public projection lost gateway label or exposed credential: %+v", settings.Gateways)
		}
	}
}
