package shop

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Category is a managed, stable merchandising identity. Display names may change
// without disconnecting products or automatic collection rules.
type Category struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Slug         string  `json:"slug"`
	ParentID     *string `json:"parentId"`
	Image        string  `json:"image"`
	Description  string  `json:"description"`
	Active       bool    `json:"active"`
	Position     int     `json:"position"`
	Revision     int     `json:"revision"`
	ProductCount int     `json:"productCount"`
}

// Brand is optional for a product; an absent brand is represented by a null
// brandId rather than an invented "unbranded" brand record.
type Brand struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Slug         string `json:"slug"`
	Logo         string `json:"logo"`
	Description  string `json:"description"`
	Active       bool   `json:"active"`
	Position     int    `json:"position"`
	Revision     int    `json:"revision"`
	ProductCount int    `json:"productCount"`
}

type Taxonomy struct {
	Categories []Category `json:"categories"`
	Brands     []Brand    `json:"brands"`
	Revision   int64      `json:"revision"`
}

var taxonomySlugRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,99}$`)

func meaningfulTaxonomyName(name string) bool {
	return NormalizeCatalogLabel(name) != "" && !strings.ContainsFunc(name, unicode.IsControl) && strings.ContainsFunc(name, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) })
}

func taxonomyValid(id, name, slug, description, image string, position int) error {
	if id == "" || len(id) > 100 || !meaningfulTaxonomyName(name) || len(name) > 200 || utf8.RuneCountInString(name) > 120 || !taxonomySlugRE.MatchString(slug) || len(description) > 2000 || !LocalImage(image) || position < 0 || position > 1000 {
		return fmt.Errorf("%w: نام، آدرس انگلیسی و تصویر دسته‌بندی یا برند را بررسی کنید", ErrInvalid)
	}
	return nil
}

func (c Category) Validate() error {
	if c.ParentID != nil && (*c.ParentID == "" || len(*c.ParentID) > 100 || *c.ParentID == c.ID) {
		return fmt.Errorf("%w: دسته‌بندی مادر معتبر نیست", ErrInvalid)
	}
	return taxonomyValid(c.ID, c.Name, c.Slug, c.Description, c.Image, c.Position)
}

func (b Brand) Validate() error {
	return taxonomyValid(b.ID, b.Name, b.Slug, b.Description, b.Logo, b.Position)
}
