package shop

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// DeliveryMethod is an owner-defined tariff, never a claim of a live carrier quote.
// All amounts use IRR; delivery windows count calendar days in Tehran.
type DeliveryMethod struct {
	ID               string           `json:"id"`
	Name             string           `json:"name"`
	Kind             string           `json:"kind"`
	Carrier          string           `json:"carrier"`
	Fee              int64            `json:"fee"`
	FreeAbove        int64            `json:"freeAbove"`
	MinSubtotal      int64            `json:"minSubtotal"`
	MaxWeightGrams   int              `json:"maxWeightGrams"`
	Provinces        []string         `json:"provinces"`
	Cities           []string         `json:"cities"`
	ExcludeProvinces []string         `json:"excludeProvinces"`
	ExcludeCities    []string         `json:"excludeCities"`
	Regions          []DeliveryRegion `json:"regions"`
	MinDays          int              `json:"minDays"`
	MaxDays          int              `json:"maxDays"`
	PickupAddress    string           `json:"pickupAddress"`
	Enabled          bool             `json:"enabled"`
}

// DeliveryRegion overrides a method's tariff for one geographic scope. The
// first enabled matching region wins; method-level exclusions always win.
type DeliveryRegion struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Provinces        []string `json:"provinces"`
	Cities           []string `json:"cities"`
	ExcludeProvinces []string `json:"excludeProvinces"`
	ExcludeCities    []string `json:"excludeCities"`
	Fee              int64    `json:"fee"`
	FreeAbove        int64    `json:"freeAbove"`
	Enabled          bool     `json:"enabled"`
}
type DeliverySelection struct {
	MethodID string `json:"methodId"`
	Province string `json:"province"`
	City     string `json:"city"`
}
type DeliveryQuote struct {
	RegionID      string `json:"regionId,omitempty"`
	MethodID      string `json:"methodId"`
	Name          string `json:"name"`
	Kind          string `json:"kind"`
	Carrier       string `json:"carrier"`
	Fee           int64  `json:"fee"`
	Postpaid      bool   `json:"postpaid"`
	From          string `json:"from"`
	To            string `json:"to"`
	PickupAddress string `json:"pickupAddress,omitempty"`
}
type Shipment struct {
	Carrier      string    `json:"carrier"`
	TrackingCode string    `json:"trackingCode"`
	Note         string    `json:"note"`
	ShippedAt    time.Time `json:"shippedAt,omitempty"`
}

var methodIDRE = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,79}$`)

func (m DeliveryMethod) Validate() error {
	if err := validateDeliveryPlaces(m.Provinces, m.Cities, m.ExcludeProvinces, m.ExcludeCities); err != nil {
		return err
	}
	if len(m.Regions) > 50 {
		return fmt.Errorf("%w: حداکثر ۵۰ تعرفه منطقه‌ای برای هر روش مجاز است", ErrInvalid)
	}
	seen := map[string]bool{}
	for _, region := range m.Regions {
		if !methodIDRE.MatchString(region.ID) || seen[region.ID] || len(region.Name) > 200 || region.Fee < 0 || region.Fee > 1_000_000_000_000 || region.FreeAbove < 0 || region.FreeAbove > 1_000_000_000_000_000 {
			return fmt.Errorf("%w: تعرفه منطقه‌ای را بررسی کنید", ErrInvalid)
		}
		seen[region.ID] = true
		if err := validateDeliveryPlaces(region.Provinces, region.Cities, region.ExcludeProvinces, region.ExcludeCities); err != nil {
			return err
		}
	}
	if !methodIDRE.MatchString(m.ID) || strings.TrimSpace(m.Name) == "" || len(m.Name) > 200 || !slices.Contains([]string{"shipping", "courier", "pickup"}, m.Kind) || len(m.Carrier) > 100 || m.Fee < 0 || m.Fee > 1_000_000_000_000 || m.FreeAbove < 0 || m.FreeAbove > 1_000_000_000_000_000 || m.MinSubtotal < 0 || m.MinSubtotal > 1_000_000_000_000_000 || m.MaxWeightGrams < 0 || m.MaxWeightGrams > 1_000_000 || m.MinDays < 0 || m.MaxDays < m.MinDays || m.MaxDays > 90 || len(m.PickupAddress) > 1000 || len(m.Provinces) > 40 || len(m.Cities) > 200 {
		return fmt.Errorf("%w: شرایط روش ارسال را بررسی کنید", ErrInvalid)
	}
	if m.Kind == "pickup" && strings.TrimSpace(m.PickupAddress) == "" {
		return fmt.Errorf("%w: نشانی تحویل حضوری لازم است", ErrInvalid)
	}
	for _, place := range append(slices.Clone(m.Provinces), m.Cities...) {
		if strings.TrimSpace(place) == "" || len(place) > 100 {
			return ErrInvalid
		}
	}
	return nil
}
func validateDeliveryPlaces(provinces, cities, excludeProvinces, excludeCities []string) error {
	if len(provinces) > 40 || len(excludeProvinces) > 40 || len(cities) > 200 || len(excludeCities) > 200 {
		return ErrInvalid
	}
	for _, group := range [][]string{provinces, cities, excludeProvinces, excludeCities} {
		for _, place := range group {
			if strings.TrimSpace(place) == "" || len(place) > 100 {
				return ErrInvalid
			}
		}
	}
	return nil
}
func geographicMatch(provinces, cities, excludeProvinces, excludeCities []string, selection DeliverySelection) bool {
	return matchesPlace(provinces, selection.Province) && matchesPlace(cities, selection.City) && !(len(excludeProvinces) > 0 && matchesPlace(excludeProvinces, selection.Province)) && !(len(excludeCities) > 0 && matchesPlace(excludeCities, selection.City))
}
func placeName(value string) string {
	return NormalizeCatalogLabel(value)
}
func matchesPlace(places []string, value string) bool {
	return len(places) == 0 || slices.ContainsFunc(places, func(p string) bool { return placeName(p) == placeName(value) })
}
func (s Settings) DeliveryQuotes(selection DeliverySelection, subtotal int64, grams int, now time.Time) ([]DeliveryQuote, error) {
	methods := s.DeliveryMethods
	// Older instances keep their configured tariff until the owner adds methods.
	if len(methods) == 0 {
		methods = []DeliveryMethod{{ID: "standard", Name: "ارسال استاندارد", Kind: "shipping", Fee: s.Shipping, FreeAbove: s.FreeShipping, MinDays: 2, MaxDays: 5, Enabled: true}}
	}
	zone := time.FixedZone("Asia/Tehran", 3*3600+30*60)
	now = now.In(zone)
	out := []DeliveryQuote{}
	for _, m := range methods {
		if !m.Enabled || subtotal < m.MinSubtotal || m.MaxWeightGrams > 0 && grams > m.MaxWeightGrams || !geographicMatch(m.Provinces, m.Cities, m.ExcludeProvinces, m.ExcludeCities, selection) {
			continue
		}
		fee, freeAbove, regionID := m.Fee, m.FreeAbove, ""
		for _, region := range m.Regions {
			if region.Enabled && geographicMatch(region.Provinces, region.Cities, region.ExcludeProvinces, region.ExcludeCities, selection) {
				fee, freeAbove, regionID = region.Fee, region.FreeAbove, region.ID
				break
			}
		}
		postpaid := fee == 0
		if freeAbove > 0 && subtotal >= freeAbove {
			fee = 0
		}
		out = append(out, DeliveryQuote{MethodID: m.ID, RegionID: regionID, Name: m.Name, Kind: m.Kind, Carrier: m.Carrier, Fee: fee, Postpaid: postpaid, From: now.AddDate(0, 0, m.MinDays).Format("2006-01-02"), To: now.AddDate(0, 0, m.MaxDays).Format("2006-01-02"), PickupAddress: m.PickupAddress})
	}
	if len(out) == 0 {
		return out, fmt.Errorf("%w: برای این نشانی و سبد، روش تحویل فعالی وجود ندارد؛ استان و شهر را تکمیل کنید یا با فروشگاه تماس بگیرید", ErrInvalid)
	}
	return out, nil
}
