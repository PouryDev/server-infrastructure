package shop

// GatewayOption describes an installed payment adapter, never merchant secrets.
type GatewayOption struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	BNPL             bool     `json:"bnpl"`
	Sandbox          bool     `json:"sandbox"`
	Available        bool     `json:"available"`
	Description      string   `json:"description"`
	CredentialFields []string `json:"credentialFields"`
}
