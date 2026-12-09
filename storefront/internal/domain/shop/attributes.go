package shop

import (
	"fmt"
	"regexp"
	"strings"
)

// IDs are stable identities; labels may change without changing inventory or order references.
type AttributeOption struct {
	ID    string `json:"id"`
	Value string `json:"value"`
	Color string `json:"color,omitempty"`
}
type ProductAttribute struct {
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	Options []AttributeOption `json:"options"`
}

var attributeID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,80}$`)

func (p Product) ValidateAttributes() error {
	invalid := func(message string) error { return fmt.Errorf("%w: %s", ErrInvalid, message) }
	if len(p.Attributes) > 6 {
		return invalid("حداکثر ۶ ویژگی قابل انتخاب تعریف کنید")
	}
	ids, names := map[string]bool{}, map[string]bool{}
	options := map[string]map[string]bool{}
	for _, a := range p.Attributes {
		name := NormalizeCatalogLabel(a.Name)
		if !attributeID.MatchString(a.ID) || ids[a.ID] || name == "" || names[name] || len(a.Name) > 120 || len(a.Options) == 0 || len(a.Options) > 50 {
			return invalid("نام و گزینه‌های هر ویژگی باید معتبر و یکتا باشند")
		}
		ids[a.ID], names[name] = true, true
		values := map[string]bool{}
		options[a.ID] = map[string]bool{}
		for _, o := range a.Options {
			value := NormalizeCatalogLabel(o.Value)
			if !attributeID.MatchString(o.ID) || options[a.ID][o.ID] || value == "" || values[value] || len(o.Value) > 160 || o.Color != "" && !hexColorRE.MatchString(o.Color) {
				return invalid("گزینه‌های ویژگی باید نام و شناسه یکتا داشته باشند")
			}
			options[a.ID][o.ID], values[value] = true, true
		}
	}
	combinations := map[string]bool{}
	for _, v := range p.Variants {
		if len(v.Attributes) != len(p.Attributes) {
			return invalid("برای هر تنوع، همه ویژگی‌ها را انتخاب کنید")
		}
		var key strings.Builder
		for _, a := range p.Attributes {
			value := v.Attributes[a.ID]
			if !options[a.ID][value] {
				return invalid("گزینه انتخاب‌شده در ویژگی محصول وجود ندارد")
			}
			key.WriteString(a.ID + ":" + value + ";")
		}
		if len(p.Attributes) > 0 && combinations[key.String()] {
			return invalid("دو تنوع نمی‌توانند ترکیب یکسانی داشته باشند")
		}
		combinations[key.String()] = true
	}
	return nil
}
func (p Product) VariantLabel(v Variant) string {
	if len(p.Attributes) == 0 {
		return v.Name
	}
	labels := []string{}
	for _, a := range p.Attributes {
		for _, o := range a.Options {
			if o.ID == v.Attributes[a.ID] {
				labels = append(labels, a.Name+": "+o.Value)
				break
			}
		}
	}
	return strings.Join(labels, " / ")
}
func (p *Product) NormalizeVariantLabels() {
	if len(p.Attributes) == 0 {
		return
	}
	for i := range p.Variants {
		p.Variants[i].Name = p.VariantLabel(p.Variants[i])
	}
}
