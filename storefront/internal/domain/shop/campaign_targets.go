package shop

import "slices"

// MatchesLine requires each configured dimension; alternatives inside one
// dimension are ORed. Product/variant selectors keep their existing union.
func (d Discount) MatchesLine(line OrderLine) bool {
	identity := len(d.Products)+len(d.Variants) == 0 || slices.Contains(d.Products, line.ProductID) || slices.Contains(d.Variants, line.VariantID)
	category := len(d.Categories) == 0 || catalogOverlap(d.Categories, append(slices.Clone(line.CategoryPath), line.Category))
	tags := len(d.Tags) == 0 || catalogOverlap(d.Tags, line.Tags)
	return identity && category && tags
}

func catalogOverlap(a, b []string) bool {
	for _, left := range a {
		for _, right := range b {
			if NormalizeCatalogLabel(left) != "" && NormalizeCatalogLabel(left) == NormalizeCatalogLabel(right) {
				return true
			}
		}
	}
	return false
}
