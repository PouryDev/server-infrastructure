package shop

import (
	"testing"
	"time"
)

func TestIranPhones(t *testing.T) {
	for _, raw := range []string{"09121234567", "+989121234567", "۰۰۹۸۹۱۲۱۲۳۴۵۶۷", "۹۸۹۱۲۱۲۳۴۵۶۷"} {
		p, e := Phone(raw)
		if e != nil || p != "+989121234567" {
			t.Fatalf("%s: %s %v", raw, p, e)
		}
	}
	for _, raw := range []string{"+12025550123", "0989121234567", "0912123", "user@example.com"} {
		if _, e := Phone(raw); e == nil {
			t.Fatal(raw)
		}
	}
}
func TestBNPLVariantAndProductRules(t *testing.T) {
	p := BNPLPolicy{Mode: "blacklist", Variants: []string{"v1"}}
	if p.Allows("p", "v1") || !p.Allows("p", "v2") {
		t.Fatal("blacklist")
	}
	p = BNPLPolicy{Mode: "whitelist", Products: []string{"p"}}
	if !p.Allows("p", "any") || p.Allows("other", "any") {
		t.Fatal("whitelist")
	}
	if (BNPLPolicy{Mode: "unknown"}).Allows("p", "v") {
		t.Fatal("fail closed")
	}
}
func TestCampaignBounds(t *testing.T) {
	now := time.Now()
	q := Quote{Subtotal: 200000, Shipping: 50000, Lines: []OrderLine{{ProductID: "p", Price: 100000, Quantity: 2}}}
	d := Discount{Active: true, Kind: "percent", Value: 20, Cap: 30000, EndsAt: now.Add(time.Hour), PerCustomer: 1}
	if a := d.Amount(q, "", now, 0, 0, 0); a != 30000 {
		t.Fatal(a)
	}
	if d.Amount(q, "", now, 0, 1, 0) != 0 || d.Amount(q, "", d.EndsAt, 0, 0, 0) != 0 {
		t.Fatal("eligibility")
	}
	d.FirstOrder = true
	if d.Amount(q, "", now, 0, 0, 1) != 0 {
		t.Fatal("first order")
	}
	d.FirstOrder = false
	d.Variants = []string{"different"}
	if d.Amount(q, "", now, 0, 0, 0) != 0 {
		t.Fatal("scope")
	}
}
func TestBuyTwoGetOneUsesCheapestEligibleUnit(t *testing.T) {
	d := Discount{Active: true, Kind: "buy_x_get_y", BuyQuantity: 2, FreeQuantity: 1}
	q := Quote{Subtotal: 800000, Lines: []OrderLine{{ProductID: "a", Price: 300000, Quantity: 2}, {ProductID: "b", Price: 200000, Quantity: 1}}}
	if n := d.Amount(q, "", time.Now(), 0, 0, 0); n != 200000 {
		t.Fatal(n)
	}
}

func TestLocalAndInternationalPhoneLoginIdentifiers(t *testing.T) {
	for _, raw := range []string{"09350539376", "+989350539376", "00989350539376", "989350539376", "۰۹۳۵۰۵۳۹۳۷۶", "+۹۸۹۳۵۰۵۳۹۳۷۶", "\u2066+98\u00a0935\u200e0539376\u2069", "(0935) 053-93-76"} {
		got, err := Phone(raw)
		if err != nil || got != "+989350539376" {
			t.Fatalf("phone normalization: %q => %q, %v", raw, got, err)
		}
	}
}

func TestDraftPricesRemainExactWithoutAllowingUnpricedPublication(t *testing.T) {
	p := Product{ID: "draft", Slug: "draft", Name: "پیش‌نویس", Active: false, Variants: []Variant{{ID: "empty", Price: 0, Stock: 0}}}
	if err := p.Validate(); err != nil {
		t.Fatal("source draft should remain representable", err)
	}
	p.Active = true
	if p.Validate() == nil {
		t.Fatal("an unpriced draft must never be published")
	}
	p.Active = false
	p.Variants[0].Stock = 1
	p.Variants[0].Price = 4900
	if err := p.Validate(); err != nil {
		t.Fatal("historical draft price changed", err)
	}
	p.Active = true
	if p.Validate() == nil {
		t.Fatal("draft price below selling minimum was published")
	}
	p.Active = false
	p.Variants[0].Stock = 0
	p.Variants[0].Price = -1
	if p.Validate() == nil {
		t.Fatal("negative price accepted")
	}
}
