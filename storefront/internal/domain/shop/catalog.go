package shop

import (
	"slices"
	"strings"
	"time"
	"unicode"
)

// CollectionRule is data, never an SQL expression. An all rule requires the
// category group and every tag; an any rule accepts either group.
type CollectionRule struct {
	Categories []string `json:"categories"`
	Tags       []string `json:"tags"`
	Match      string   `json:"match"`
}

// NormalizeCatalogLabel makes common Persian/Arabic keyboard differences and
// incidental whitespace irrelevant to category and tag membership.
func NormalizeCatalogLabel(value string) string {
	value = strings.NewReplacer("ي", "ی", "ى", "ی", "ك", "ک", "\u200c", " ").Replace(value)
	return strings.ToLower(strings.Join(strings.Fields(value), " "))
}

func NormalizeCatalogLabels(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = NormalizeCatalogLabel(value)
		if value != "" && !slices.Contains(out, value) {
			out = append(out, value)
		}
	}
	return out
}

func ValidateCatalogLabels(values []string, maximum int) error {
	if len(values) > maximum {
		return ErrInvalid
	}
	for _, value := range values {
		if len(value) > 200 || NormalizeCatalogLabel(value) == "" || strings.ContainsFunc(value, func(r rune) bool { return unicode.IsControl(r) }) {
			return ErrInvalid
		}
	}
	return nil
}

func (c Collection) Normalized() Collection {
	if c.Mode == "" {
		c.Mode = "manual"
	}
	if c.Rule.Match == "" {
		c.Rule.Match = "all"
	}
	c.Rule.Categories = NormalizeCatalogLabels(c.Rule.Categories)
	c.Rule.Tags = NormalizeCatalogLabels(c.Rule.Tags)
	if c.ProductIDs == nil {
		c.ProductIDs = []string{}
	}
	return c
}

func (c Collection) ValidateRule() error {
	if err := ValidateCatalogLabels(c.Rule.Categories, 50); err != nil {
		return err
	}
	if err := ValidateCatalogLabels(c.Rule.Tags, 50); err != nil {
		return err
	}
	c = c.Normalized()
	if c.Mode != "manual" && c.Mode != "automatic" || c.Rule.Match != "all" && c.Rule.Match != "any" {
		return ErrInvalid
	}
	if c.Mode == "automatic" && (len(c.Rule.Categories)+len(c.Rule.Tags) == 0 || len(c.ProductIDs) != 0) {
		return ErrInvalid
	}
	return nil
}

func (c Collection) Matches(p Product) bool {
	c = c.Normalized()
	if !p.Active {
		return false
	}
	if c.Mode == "manual" {
		return slices.Contains(c.ProductIDs, p.ID)
	}
	available := slices.ContainsFunc(p.Variants, func(v Variant) bool { return v.Stock > 0 })
	if !available {
		return false
	}
	path := append(slices.Clone(p.CategoryPath), p.Category)
	category := slices.ContainsFunc(NormalizeCatalogLabels(path), func(label string) bool { return slices.Contains(c.Rule.Categories, label) })
	tags := NormalizeCatalogLabels(p.Tags)
	if c.Rule.Match == "any" {
		return category || slices.ContainsFunc(c.Rule.Tags, func(tag string) bool { return slices.Contains(tags, tag) })
	}
	return (len(c.Rule.Categories) == 0 || category) && !slices.ContainsFunc(c.Rule.Tags, func(tag string) bool { return !slices.Contains(tags, tag) }) && len(c.Rule.Categories)+len(c.Rule.Tags) > 0
}

// ProductCard contains only public data needed to render a catalog card. Its
// variants are bounded by the product's normal variant limit.
type ProductCard struct {
	Attributes   []ProductAttribute `json:"attributes,omitempty"`
	ID           string             `json:"id"`
	Slug         string             `json:"slug"`
	Name         string             `json:"name"`
	Category     string             `json:"category"`
	CategoryPath []string           `json:"categoryPath,omitempty"`
	Tags         []string           `json:"tags"`
	Brand        string             `json:"brand,omitempty"`
	Image        string             `json:"image"`
	Images       []string           `json:"images,omitempty"`
	Badge        string             `json:"badge"`
	Active       bool               `json:"active"`
	Variants     []Variant          `json:"variants"`
	CreatedAt    time.Time          `json:"createdAt,omitempty"`
	UpdatedAt    time.Time          `json:"updatedAt,omitempty"`
}

type CollectionSummary struct {
	Collection Collection    `json:"collection"`
	Count      int           `json:"count"`
	Preview    []ProductCard `json:"preview"`
}

type CollectionPage struct {
	Collection Collection    `json:"collection"`
	Products   []ProductCard `json:"products"`
	Total      int           `json:"total"`
	NextCursor string        `json:"nextCursor"`
	Revision   int64         `json:"revision"`
}

type CatalogQuery struct {
	Collection string
	Search     string
	Category   string
	Brand      string
	Tag        string
	Size       string
	Color      string
	Sort       string
	Cursor     string
	Min        int64
	Max        int64
	Limit      int
	Available  bool
	Discounted bool
}

type CatalogPage struct {
	Products   []ProductCard `json:"products"`
	Total      int           `json:"total"`
	NextCursor string        `json:"nextCursor"`
	Revision   int64         `json:"revision"`
}

type CatalogFacets struct {
	Categories []string `json:"categories"`
	Brands     []string `json:"brands"`
	Tags       []string `json:"tags"`
	Sizes      []string `json:"sizes"`
	Colors     []string `json:"colors"`
}

type CatalogEvent struct {
	Revision int64
	Lease    string
}
