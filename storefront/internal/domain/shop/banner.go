package shop

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

// PromoBanner is a fixed hero slide, not an arbitrary page or executable block.
type PromoBanner struct {
	ID          string `json:"id"`
	Image       string `json:"image"`
	MobileImage string `json:"mobileImage"`
	Alt         string `json:"alt"`
	Href        string `json:"href"`
	Active      bool   `json:"active"`
}

var promoBannerIDRE = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,79}$`)

func InternalHref(raw string) bool {
	if len(raw) > 2000 || !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") {
		return false
	}
	unsafe := func(value string) bool {
		return strings.ContainsRune(value, '\\') || strings.ContainsFunc(value, unicode.IsControl)
	}
	if unsafe(raw) {
		return false
	}
	decoded, err := url.PathUnescape(raw)
	if err != nil || unsafe(decoded) {
		return false
	}
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "" && u.Host == "" && u.User == nil && u.Opaque == "" && strings.HasPrefix(u.Path, "/") && !strings.HasPrefix(u.Path, "//") && !unsafe(u.Path)
}

func (b PromoBanner) Validate() error {
	if !promoBannerIDRE.MatchString(b.ID) || b.Image == "" || !LocalImage(b.Image) || !LocalImage(b.MobileImage) || strings.TrimSpace(b.Alt) == "" || len(b.Alt) > 300 || !InternalHref(b.Href) {
		return ErrInvalid
	}
	return nil
}

func (s Settings) PublicBanners() []PromoBanner {
	items := []PromoBanner{}
	for _, b := range s.Banners {
		if b.Active {
			items = append(items, b)
		}
	}
	return items
}
