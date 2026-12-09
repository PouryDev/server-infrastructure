package commerce

import "encoding/json"
import "fmt"
import "github.com/PouryDev/storefront/internal/domain/shop"

func (s *Service) GatewayOptions(u shop.User) ([]shop.GatewayOption, error) {
	if u.Role != "admin" {
		return nil, shop.ErrForbidden
	}
	if registry, ok := s.payments.(interface{ GatewayOptions() []shop.GatewayOption }); ok {
		return registry.GatewayOptions(), nil
	}
	return []shop.GatewayOption{}, nil
}

func (s *Service) updateGatewayCredentials(g *shop.Gateway) error {
	if g.ClearCredential {
		if g.Enabled || g.Sandbox {
			return fmt.Errorf("%w: ابتدا درگاه را غیرفعال کنید", shop.ErrInvalid)
		}
		g.Credential = ""
	}
	if len(g.CredentialUpdates) > 0 {
		if g.Sandbox {
			return shop.ErrInvalid
		}
		registry, ok := s.payments.(interface{ GatewayOptions() []shop.GatewayOption })
		if !ok {
			return shop.ErrInvalid
		}
		allowed := map[string]bool{}
		for _, o := range registry.GatewayOptions() {
			if o.ID == g.ID {
				for _, field := range o.CredentialFields {
					allowed[field] = true
				}
			}
		}
		values := map[string]string{}
		if g.BNPL && g.Credential != "" {
			if json.Unmarshal([]byte(g.Credential), &values) != nil {
				return shop.ErrInvalid
			}
		}
		for field, value := range g.CredentialUpdates {
			if !allowed[field] || len(value) > 2000 {
				return shop.ErrInvalid
			}
			if value != "" {
				values[field] = value
			}
		}
		if g.BNPL {
			encoded, err := json.Marshal(values)
			if err != nil {
				return shop.ErrInvalid
			}
			g.Credential = string(encoded)
		} else if values["merchant"] != "" {
			g.Credential = values["merchant"]
		}
	}
	g.CredentialUpdates = nil
	g.ClearCredential = false
	g.Configured = g.Credential != ""
	return nil
}
