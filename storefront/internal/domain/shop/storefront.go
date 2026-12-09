package shop

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Theme describes the public storefront template and its brand colors.
type Theme struct {
	Template string `json:"template,omitempty"`
	Mode     string `json:"mode,omitempty"`
	DarkLogo bool   `json:"darkLogo,omitempty"`
	Primary  string `json:"primary"`
	Accent   string `json:"accent"`
}

type ContentLink struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}
type ContentPage struct {
	Title string        `json:"title"`
	Body  string        `json:"body"`
	Links []ContentLink `json:"links,omitempty"`
}

// CatalogPromotion contains only unconditional, public automatic discounts.
type CatalogPromotion struct {
	ID         string    `json:"id"`
	Kind       string    `json:"kind"`
	Value      int64     `json:"value"`
	Cap        int64     `json:"cap"`
	Products   []string  `json:"products"`
	Variants   []string  `json:"variants"`
	Categories []string  `json:"categories"`
	StartsAt   time.Time `json:"startsAt"`
	EndsAt     time.Time `json:"endsAt"`
}

// UnmarshalJSON accepts the template name stored by older installations.
// The single template maps that legacy value to its default brand colors.
func (t *Theme) UnmarshalJSON(raw []byte) error {
	if len(raw) > 0 && raw[0] == '"' {
		var legacy string
		if err := json.Unmarshal(raw, &legacy); err != nil {
			return err
		}
		*t = Theme{}
		if legacy == "jemeh shop" || legacy == "jemeh-shop" {
			t.Template = "jemeh-shop"
		}
		return nil
	}
	type plain Theme
	return json.Unmarshal(raw, (*plain)(t))
}

func (t Theme) Defaults() Theme {
	if t.Template == "lenz-studio" {
		if t.Primary == "" {
			t.Primary = "#3e503b"
		}
		if t.Accent == "" {
			t.Accent = "#9c654f"
		}
	}
	if t.Template == "hamid-diamond" {
		if t.Primary == "" {
			t.Primary = "#087f5b"
		}
		if t.Accent == "" {
			t.Accent = "#087f5b"
		}
	}
	if t.Template == "ulduz-gallery" {
		if t.Primary == "" {
			t.Primary = "#7b243c"
		}
		if t.Accent == "" {
			t.Accent = "#a66b4f"
		}
	}
	if t.Template == "jemeh-shop" {
		if t.Mode == "" {
			t.Mode = "dark"
		}
		if t.Primary == "" {
			t.Primary = "#bf224a"
		}
		if t.Accent == "" {
			t.Accent = "#fb7185"
		}
	}
	if t.Mode == "" {
		t.Mode = "light"
	}
	if t.Primary == "" {
		t.Primary = "#00bf6f"
	}
	if t.Accent == "" {
		t.Accent = "#ff5f55"
	}
	return t
}

func (t Theme) Validate() error {
	if t.Template != "" && t.Template != "classic" && t.Template != "jemeh-shop" && t.Template != "ulduz-gallery" && t.Template != "hamid-diamond" && t.Template != "lenz-studio" {
		return ErrInvalid
	}
	if t.Mode != "" && t.Mode != "light" && t.Mode != "dark" {
		return ErrInvalid
	}
	if t.Primary != "" && !hexColorRE.MatchString(t.Primary) || t.Accent != "" && !hexColorRE.MatchString(t.Accent) {
		return ErrInvalid
	}
	return nil
}

type Collection struct {
	Mode        string         `json:"mode"`
	Rule        CollectionRule `json:"rule"`
	ID          string         `json:"id"`
	Slug        string         `json:"slug"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Image       string         `json:"image"`
	ProductIDs  []string       `json:"productIds"`
	Active      bool           `json:"active"`
	Position    int            `json:"position"`
}

func (c *Collection) UnmarshalJSON(raw []byte) error {
	type plain Collection
	var in struct {
		plain
		Enabled bool  `json:"enabled"`
		Active  *bool `json:"active"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return err
	}
	*c = Collection(in.plain)
	if err := ValidateCatalogLabels(c.Rule.Categories, 50); err != nil {
		return err
	}
	if err := ValidateCatalogLabels(c.Rule.Tags, 50); err != nil {
		return err
	}
	if in.Active != nil {
		c.Active = *in.Active
	} else {
		c.Active = in.Enabled
	}
	if c.Slug == "" {
		c.Slug = strings.ToLower(strings.ReplaceAll(c.ID, "_", "-"))
	}
	if c.ProductIDs == nil {
		c.ProductIDs = []string{}
	}
	*c = c.Normalized()
	return nil
}

var collectionSlugRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,99}$`)

func (c Collection) Validate() error {
	if err := c.ValidateRule(); err != nil {
		return err
	}
	if c.ID == "" || len(c.ID) > 100 || !collectionSlugRE.MatchString(c.Slug) || strings.TrimSpace(c.Name) == "" || len(c.Name) > 200 || len(c.Description) > 3000 || !LocalImage(c.Image) || len(c.ProductIDs) > 500 || c.Position < 0 || c.Position > 1000 {
		return ErrInvalid
	}
	seen := map[string]bool{}
	for _, id := range c.ProductIDs {
		if id == "" || len(id) > 100 || seen[id] {
			return ErrInvalid
		}
		seen[id] = true
	}
	return nil
}

// MarketplaceSettings protects a merchant-facing catalog export. This is an
// onboarding adapter, not a claim that a marketplace has approved the store.
type MarketplaceSettings struct {
	Enabled    bool   `json:"enabled"`
	Token      string `json:"token,omitempty"`
	ClearToken bool   `json:"clearToken,omitempty"`
	Configured bool   `json:"configured"`
}

// Seller omits configuration managed by the infrastructure administrator.
func (s Settings) Seller() Settings {
	s = s.Public()
	s.EnamadHTML = ""
	s.Gateways = []Gateway{}
	s.Torob = TorobSettings{}
	s.SnappShop = MarketplaceSettings{}
	s.GapchiURL, s.GapchiChannel = "", ""
	s.GapchiIdentityConfigured = false
	s.Theme = s.Theme.Defaults()
	return s
}

// Storefront exposes only shopper-visible settings and enabled payment labels.
func (s Settings) Storefront() Settings {
	// Public projections already contain redacted gateway labels. Preserve
	// their configured indicator when applying this allowlist again.
	configured := make(map[string]bool, len(s.Gateways))
	for _, g := range s.Gateways {
		configured[g.ID] = g.Credential != "" || g.Configured
	}
	s = s.Public()
	s.Banners = s.PublicBanners()
	s.Theme = s.Theme.Defaults()
	s.Torob = TorobSettings{}
	s.SnappShop = MarketplaceSettings{}
	s.GapchiIdentityConfigured = false
	s.Collections = nil
	gateways := []Gateway{}
	for _, g := range s.Gateways {
		g.Configured = configured[g.ID]
		if g.Enabled && g.Configured {
			g.Policy = BNPLPolicy{}
			gateways = append(gateways, g)
		}
	}
	s.Gateways = gateways
	if !s.Modules["support"] {
		s.GapchiURL, s.GapchiChannel = "", ""
	}
	return s
}

func (s Settings) PublicCollections() []Collection {
	items := []Collection{}
	if !s.Modules["collections"] {
		return items
	}
	for _, c := range s.Collections {
		if c.Active {
			c.ProductIDs = slices.Clone(c.ProductIDs)
			if c.ProductIDs == nil {
				c.ProductIDs = []string{}
			}
			items = append(items, c)
		}
	}
	slices.SortStableFunc(items, func(a, b Collection) int { return a.Position - b.Position })
	return items
}
