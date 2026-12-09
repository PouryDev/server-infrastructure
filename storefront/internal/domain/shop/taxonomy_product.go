package shop

import "encoding/json"

// MarshalJSON preserves label-only legacy imports while representing genuinely
// absent brands as JSON null. Once identities are resolved, the ID is explicit.
func (p Product) MarshalJSON() ([]byte, error) {
	type plain Product
	var brand json.RawMessage
	if p.BrandID != nil {
		raw, err := json.Marshal(p.BrandID)
		if err != nil {
			return nil, err
		}
		brand = raw
	} else if p.Brand == "" || p.BrandIDExplicit {
		brand = json.RawMessage("null")
	}
	return json.Marshal(struct {
		plain
		BrandID json.RawMessage `json:"brandId,omitempty"`
	}{plain: plain(p), BrandID: brand})
}

// UnmarshalJSON distinguishes an explicit null brandId from a legacy request
// that only sent a brand label. Explicit null always means "remove the brand".
func (p *Product) UnmarshalJSON(raw []byte) error {
	type plain Product
	in := struct {
		*plain
		BrandID json.RawMessage `json:"brandId"`
	}{plain: (*plain)(p)}
	if err := json.Unmarshal(raw, &in); err != nil {
		return err
	}
	p.BrandIDExplicit = len(in.BrandID) > 0
	if p.BrandIDExplicit {
		return json.Unmarshal(in.BrandID, &p.BrandID)
	}
	p.BrandID = nil
	return nil
}
