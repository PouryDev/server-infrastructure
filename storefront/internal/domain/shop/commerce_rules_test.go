package shop

import (
	"strings"
	"testing"
	"time"
)

func TestCampaignCategoryDescendantsAndTagsTargetOnlyEligibleLines(t *testing.T) {
	now := time.Now().UTC()
	d := Discount{Active: true, StartsAt: now.Add(-time.Hour), Kind: "percent", Value: 10, Categories: []string{"پوشاك"}, Tags: []string{"تابستان", "تازه"}}
	q := Quote{Subtotal: 600000, Lines: []OrderLine{{ProductID: "one", Category: "پیراهن", CategoryPath: []string{"پوشاک", "مردانه", "پیراهن"}, Tags: []string{"تازه"}, Price: 100000, Quantity: 2}, {ProductID: "two", Category: "پوشاک", Tags: []string{"زمستان"}, Price: 100000, Quantity: 2}, {ProductID: "three", Category: "خانه", Tags: []string{"تازه"}, Price: 100000, Quantity: 2}}}
	if got := d.Amount(q, "", now, 0, 0, 0); got != 20000 {
		t.Fatal(got)
	}
	d.Products = []string{"two"}
	if got := d.Amount(q, "", now, 0, 0, 0); got != 0 {
		t.Fatal("dimensions must intersect", got)
	}
	d.Tags = nil
	if got := d.Amount(q, "", now, 0, 0, 0); got != 20000 {
		t.Fatal(got)
	}
}

func TestRegionalDeliveryExclusionPrecedenceFallbackAndThreshold(t *testing.T) {
	method := DeliveryMethod{ID: "post", Name: "پست", Kind: "shipping", Enabled: true, Fee: 800000, FreeAbove: 10000000, MinDays: 1, MaxDays: 3, ExcludeCities: []string{"كاشان"}, Regions: []DeliveryRegion{{ID: "tehran-city", Enabled: true, Provinces: []string{"تهران"}, Cities: []string{"تهران"}, Fee: 300000, FreeAbove: 2000000}, {ID: "tehran-province", Enabled: true, Provinces: []string{"تهران"}, Fee: 500000}, {ID: "north", Enabled: false, Provinces: []string{"گیلان"}, Fee: 0}}}
	if err := method.Validate(); err != nil {
		t.Fatal(err)
	}
	settings := Settings{DeliveryMethods: []DeliveryMethod{method}}
	for _, tc := range []struct {
		province, city string
		subtotal, fee  int64
		region         string
	}{{"تهران", "تهران", 1000000, 300000, "tehran-city"}, {"تهران", "تهران", 2000000, 0, "tehran-city"}, {"تهران", "ری", 10000000, 500000, "tehran-province"}, {"گیلان", "رشت", 1000000, 800000, ""}, {"فارس", "شیراز", 10000000, 0, ""}} {
		out, err := settings.DeliveryQuotes(DeliverySelection{Province: tc.province, City: tc.city}, tc.subtotal, 100, time.Now())
		if err != nil || len(out) != 1 || out[0].Fee != tc.fee || out[0].RegionID != tc.region {
			t.Fatal(tc, out, err)
		}
	}
	if _, err := settings.DeliveryQuotes(DeliverySelection{Province: "اصفهان", City: "کاشان"}, 100000000, 0, time.Now()); err == nil {
		t.Fatal("excluded city must remain unavailable, even for free shipping")
	}
	method.Provinces = []string{"تهران"}
	settings.DeliveryMethods = []DeliveryMethod{method}
	if _, err := settings.DeliveryQuotes(DeliverySelection{Province: "گیلان", City: "رشت"}, 1000000, 0, time.Now()); err == nil {
		t.Fatal("method include scope ignored")
	}
	method.Regions[0].ExcludeCities = []string{"تهران"}
	settings.DeliveryMethods = []DeliveryMethod{method}
	out, err := settings.DeliveryQuotes(DeliverySelection{Province: "تهران", City: "تهران"}, 1000000, 0, time.Now())
	if err != nil || out[0].Fee != 500000 {
		t.Fatal(out, err)
	}
}

func TestRegionalDeliveryRejectsInvalidRules(t *testing.T) {
	base := DeliveryMethod{ID: "post", Name: "پست", Kind: "shipping", MinDays: 1, MaxDays: 3, Regions: []DeliveryRegion{{ID: "area", Enabled: true}}}
	base.Regions[0].Fee = -1
	if base.Validate() == nil {
		t.Fatal("negative fee accepted")
	}
	base.Regions[0].Fee = 0
	base.Regions = append(base.Regions, base.Regions[0])
	if base.Validate() == nil {
		t.Fatal("duplicate rule identity accepted")
	}
	base.Regions = base.Regions[:1]
	base.ExcludeCities = []string{" "}
	if base.Validate() == nil {
		t.Fatal("empty exclusion accepted")
	}
}

func TestEnamadCanonicalBadgeAndFailClosedPublicProjection(t *testing.T) {
	raw := `<a target='_blank' href='https://trustseal.enamad.ir/?id=123&amp;Code=abc' referrerpolicy='origin'><img style='cursor:pointer' src='https://trustseal.enamad.ir/logo.aspx?id=123&amp;Code=abc' code='abc'></a>`
	safe, err := SanitizeEnamad(raw)
	if err != nil || !strings.Contains(safe, `rel="noopener external"`) || strings.Contains(safe, "style=") {
		t.Fatal(safe, err)
	}
	again, err := SanitizeEnamad(safe)
	if err != nil || again != safe {
		t.Fatal(again, err)
	}
	settings := Settings{EnamadHTML: raw}
	if settings.Storefront().EnamadHTML != safe || settings.Seller().EnamadHTML != "" {
		t.Fatal("wrong visibility")
	}
	for _, bad := range []string{`<script>alert(1)</script>` + raw, strings.Replace(raw, "<img ", `<img onerror='alert(1)' `, 1), strings.ReplaceAll(raw, "https://trustseal.enamad.ir/", "javascript:alert(1)/"), strings.ReplaceAll(raw, "trustseal.enamad.ir", "trustseal.enamad.ir.evil.test"), strings.ReplaceAll(raw, "https://", "http://"), `<iframe src='https://enamad.ir'></iframe>`} {
		if _, err := SanitizeEnamad(bad); err == nil {
			t.Fatal("unsafe badge accepted", bad)
		}
		if got := (Settings{EnamadHTML: bad}).Public().EnamadHTML; got != "" {
			t.Fatal("unsafe legacy data exposed", got)
		}
	}
}
