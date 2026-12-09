package shop

import (
	"net/url"
	"regexp"
	"strings"
)

func LocalImage(raw string) bool {
	if raw == "" {
		return true
	}
	if (!strings.HasPrefix(raw, "/assets/") && !strings.HasPrefix(raw, "/media/")) || strings.ContainsAny(raw, "\\\r\n") {
		return false
	}
	u, err := url.Parse(raw)
	return err == nil && u.Host == "" && u.Scheme == ""
}

var hexColorRE = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func (p Product) ValidateDetails() error {
	if len(p.Brand) > 200 || len(p.Guarantee) > 200 || p.WeightGrams < 0 || p.WeightGrams > 1_000_000 || len(p.Images) > 12 || len(p.Specs) > 40 || len(p.Description) > 30000 || len(p.Category) > 200 {
		return ErrInvalid
	}
	for _, image := range p.Images {
		if !LocalImage(image) || image == "" {
			return ErrInvalid
		}
	}
	for k, v := range p.Specs {
		if strings.TrimSpace(k) == "" || len(k) > 100 || len(v) > 1000 {
			return ErrInvalid
		}
	}
	for _, v := range p.Variants {
		if len(v.Name) > 200 && len(p.Attributes) == 0 || len(v.Name) > 2000 || len(v.SKU) > 100 || len(v.Size) > 80 || len(v.ColorName) > 80 || v.Color != "" && !hexColorRE.MatchString(v.Color) || !LocalImage(v.Image) || v.OldPrice != 0 && (v.OldPrice < v.Price || v.OldPrice > 1_000_000_000_000) || v.Price%10 != 0 || v.OldPrice%10 != 0 {
			return ErrInvalid
		}
	}
	return nil
}
func (s Settings) Validate() error {
	if s.ReturnPolicy.Mode != "" && s.ReturnPolicy.Mode != "standard" && s.ReturnPolicy.Mode != "exceptions" || len(s.ReturnPolicy.Notice) > 3000 {
		return ErrInvalid
	}

	if len(s.Description) > 3000 || len(s.SocialLinks) > 10 || len(s.ContentPages) > 20 {
		return ErrInvalid
	}
	links := append([]ContentLink(nil), s.SocialLinks...)
	for key, page := range s.ContentPages {
		if !taxonomySlugRE.MatchString(key) || len(page.Title) > 300 || len(page.Body) > 30000 || len(page.Links) > 10 {
			return ErrInvalid
		}
		links = append(links, page.Links...)
	}
	for _, link := range links {
		u, err := url.Parse(link.URL)
		if err != nil || len(link.Label) > 200 || len(link.URL) > 2000 || u.User != nil || (u.Scheme != "https" || u.Host == "") && !InternalHref(link.URL) {
			return ErrInvalid
		}
	}
	if err := s.OrderNotifications.Validate(); err != nil {
		return err
	}
	if _, err := SanitizeEnamad(s.EnamadHTML); err != nil {
		return err
	}
	if len(s.DeliveryMethods) > 20 || len(s.Torob.WebhookToken) > 4000 || len(s.SnappShop.Token) > 4000 || len(s.GapchiIdentitySecret) > 4000 || len(s.Collections) > 100 || len(s.Banners) > 20 || len(s.GapchiChannel) > 200 {
		return ErrInvalid
	}
	if err := s.Theme.Validate(); err != nil {
		return err
	}
	bannerIDs := map[string]bool{}
	for _, banner := range s.Banners {
		if err := banner.Validate(); err != nil {
			return err
		}
		if bannerIDs[banner.ID] {
			return ErrInvalid
		}
		bannerIDs[banner.ID] = true
	}
	collectionIDs, slugs := map[string]bool{}, map[string]bool{}
	for _, c := range s.Collections {
		if err := c.Validate(); err != nil {
			return err
		}
		if collectionIDs[c.ID] || slugs[c.Slug] {
			return ErrInvalid
		}
		collectionIDs[c.ID], slugs[c.Slug] = true, true
	}
	seen := map[string]bool{}
	for _, m := range s.DeliveryMethods {
		if e := m.Validate(); e != nil {
			return e
		}
		if seen[m.ID] {
			return ErrInvalid
		}
		seen[m.ID] = true
	}
	return nil
}
