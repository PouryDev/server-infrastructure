package shop

import "strings"

// WishlistIDs bounds a customer's list and preserves the order of first
// selection. It never accepts a customer ID from the browser.
func WishlistIDs(raw []string) ([]string, error) {
	if len(raw) > 500 {
		return nil, ErrInvalid
	}
	out := make([]string, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for _, value := range raw {
		id := strings.TrimSpace(value)
		if id == "" || len(id) > 100 || strings.ContainsAny(id, "\r\n\x00") {
			return nil, ErrInvalid
		}
		if !seen[id] {
			out = append(out, id)
			seen[id] = true
		}
	}
	return out, nil
}
