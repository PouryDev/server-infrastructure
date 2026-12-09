package shop

import (
	"encoding/json"
	"testing"
	"time"
)

func TestDeliveryTariffsAndDestination(t *testing.T) {
	now := time.Date(2026, 11, 19, 21, 0, 0, 0, time.UTC)
	s := Settings{DeliveryMethods: []DeliveryMethod{
		{ID: "post", Name: "پست", Kind: "shipping", Enabled: true, Fee: 800000, FreeAbove: 15000000, MinDays: 2, MaxDays: 5},
		{ID: "courier", Name: "پیک", Kind: "courier", Enabled: true, Fee: 1200000, Cities: []string{"تهران"}, MinDays: 0, MaxDays: 1, MaxWeightGrams: 1000},
		{ID: "pickup", Name: "دریافت", Kind: "pickup", Enabled: true, PickupAddress: "خیابان نمونه", MinDays: 1, MaxDays: 2},
		{ID: "off", Name: "غیرفعال", Kind: "shipping", Enabled: false},
	}}
	quotes, e := s.DeliveryQuotes(DeliverySelection{City: "تهران"}, 15000000, 500, now)
	if e != nil || len(quotes) != 3 || quotes[0].Fee != 0 || quotes[1].Fee != 1200000 || quotes[2].PickupAddress == "" {
		t.Fatalf("%+v %v", quotes, e)
	}
	if quotes[0].From != "2026-11-22" {
		t.Fatalf("Tehran calendar date: %s", quotes[0].From)
	}
	quotes, e = s.DeliveryQuotes(DeliverySelection{City: "شیراز"}, 100000, 1500, now)
	if e != nil || len(quotes) != 2 || quotes[0].Fee != 800000 {
		t.Fatalf("%+v %v", quotes, e)
	}
	s.DeliveryMethods = s.DeliveryMethods[3:]
	if _, e = s.DeliveryQuotes(DeliverySelection{}, 100000, 0, now); e == nil {
		t.Fatal("accepted all disabled methods")
	}
}

func TestDeliveryGeographyNormalizesIncludesAndExcludes(t *testing.T) {
	for _, tc := range []struct {
		name                            string
		provinces, cities               []string
		excludeProvinces, excludeCities []string
		selection                       DeliverySelection
		available                       bool
	}{
		{name: "Arabic alef maksura inclusion", provinces: []string{" گىلان "}, cities: []string{"رى"}, selection: DeliverySelection{Province: "گیلان", City: "ری"}, available: true},
		{name: "mixed Latin case inclusion", provinces: []string{"TeHran"}, cities: []string{"REY"}, selection: DeliverySelection{Province: "tehran", City: "rey"}, available: true},
		{name: "Arabic province exclusion", excludeProvinces: []string{"گىلان"}, selection: DeliverySelection{Province: "گیلان"}},
		{name: "Arabic city exclusion", excludeCities: []string{"رى"}, selection: DeliverySelection{City: "ری"}},
		{name: "mixed Latin province exclusion", excludeProvinces: []string{"TeHran"}, selection: DeliverySelection{Province: "TEHRAN"}},
		{name: "mixed Latin city exclusion", excludeCities: []string{"ReY"}, selection: DeliverySelection{City: "REY"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			settings := Settings{DeliveryMethods: []DeliveryMethod{{ID: "post", Name: "پست", Kind: "shipping", Enabled: true, Fee: 100000, Provinces: tc.provinces, Cities: tc.cities, ExcludeProvinces: tc.excludeProvinces, ExcludeCities: tc.excludeCities}}}
			quotes, err := settings.DeliveryQuotes(tc.selection, 1000000, 100, time.Now())
			if tc.available {
				if err != nil || len(quotes) != 1 || quotes[0].Fee != 100000 {
					t.Fatalf("expected matching delivery method, got %+v, %v", quotes, err)
				}
			} else if err == nil || len(quotes) != 0 {
				t.Fatalf("expected exclusion to match, got %+v, %v", quotes, err)
			}
		})
	}
}

func TestLegacyDeliveryAndValidation(t *testing.T) {
	quotes, e := (Settings{Shipping: 50000, FreeShipping: 100000}).DeliveryQuotes(DeliverySelection{}, 100000, 0, time.Now())
	if e != nil || quotes[0].Fee != 0 || quotes[0].MethodID != "standard" {
		t.Fatal(quotes, e)
	}
	for _, m := range []DeliveryMethod{{ID: "x", Name: "x", Kind: "pickup"}, {ID: "x", Name: "x", Kind: "shipping", MinDays: 5, MaxDays: 2}, {ID: "x", Name: "x", Kind: "shipping", Fee: -1}} {
		if m.Validate() == nil {
			t.Fatal(m)
		}
	}
}

func TestDeliveryPostpaidUsesConfiguredTariffBeforeFreeShipping(t *testing.T) {
	for _, tc := range []struct {
		name     string
		settings Settings
		fee      int64
		postpaid bool
		regionID string
	}{
		{name: "zero method", settings: Settings{DeliveryMethods: []DeliveryMethod{{ID: "post", Enabled: true}}}, postpaid: true},
		{name: "paid method", settings: Settings{DeliveryMethods: []DeliveryMethod{{ID: "post", Enabled: true, Fee: 800000}}}, fee: 800000},
		{name: "paid method waived above threshold", settings: Settings{DeliveryMethods: []DeliveryMethod{{ID: "post", Enabled: true, Fee: 800000, FreeAbove: 1000000}}}},
		{name: "zero regional override", settings: Settings{DeliveryMethods: []DeliveryMethod{{ID: "post", Enabled: true, Fee: 800000, Regions: []DeliveryRegion{{ID: "tehran", Enabled: true, Cities: []string{"تهران"}}}}}}, postpaid: true, regionID: "tehran"},
		{name: "paid regional override", settings: Settings{DeliveryMethods: []DeliveryMethod{{ID: "post", Enabled: true, Regions: []DeliveryRegion{{ID: "tehran", Enabled: true, Cities: []string{"تهران"}, Fee: 300000}}}}}, fee: 300000, regionID: "tehran"},
		{name: "paid regional override waived above threshold", settings: Settings{DeliveryMethods: []DeliveryMethod{{ID: "post", Enabled: true, Regions: []DeliveryRegion{{ID: "tehran", Enabled: true, Cities: []string{"تهران"}, Fee: 300000, FreeAbove: 1000000}}}}}, regionID: "tehran"},
		{name: "legacy zero tariff", postpaid: true},
		{name: "legacy paid tariff waived above threshold", settings: Settings{Shipping: 50000, FreeShipping: 1000000}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			quotes, err := tc.settings.DeliveryQuotes(DeliverySelection{City: "تهران"}, 1000000, 100, time.Now())
			if err != nil || len(quotes) != 1 {
				t.Fatalf("expected one delivery quote, got %+v, %v", quotes, err)
			}
			quote := quotes[0]
			if quote.Fee != tc.fee || quote.Postpaid != tc.postpaid || quote.RegionID != tc.regionID {
				t.Fatalf("expected fee=%d, postpaid=%v, region=%q; got %+v", tc.fee, tc.postpaid, tc.regionID, quote)
			}
			encoded, err := json.Marshal(quote)
			if err != nil {
				t.Fatal(err)
			}
			var payload map[string]any
			if err := json.Unmarshal(encoded, &payload); err != nil {
				t.Fatal(err)
			}
			if got, exists := payload["postpaid"]; !exists || got != tc.postpaid {
				t.Fatalf("quote must serialize explicit postpaid=%v: %s", tc.postpaid, encoded)
			}
		})
	}
}

func TestProductDetailsRejectUnsafeAndInconsistentValues(t *testing.T) {
	base := Product{Variants: []Variant{{Price: 100000, OldPrice: 120000, Color: "#123456", Image: "/media/photo"}}, Images: []string{"/media/photo"}, Specs: map[string]string{"جنس": "پنبه"}}
	if e := base.ValidateDetails(); e != nil {
		t.Fatal(e)
	}
	for _, variant := range []Variant{{Price: 100000, OldPrice: 90000}, {Price: 100001}, {Price: 100000, Color: "red;display:none"}, {Price: 100000, Image: "//evil.test/x"}} {
		p := base
		p.Variants = []Variant{variant}
		if p.ValidateDetails() == nil {
			t.Fatal(variant)
		}
	}
	if LocalImage("//evil.test") || LocalImage("/media/\\bad-image") || !LocalImage("/media/photo") {
		t.Fatal("local image URL validation")
	}
}
