package payments

import "github.com/PouryDev/storefront/internal/domain/shop"

func (r Registry) GatewayOptions() []shop.GatewayOption {
	result := []shop.GatewayOption{}
	names := map[string]string{"zibal": "زیبال", "zarinpal": "زرین‌پال", "snappay": "اسنپ‌پی", "digipay": "دیجی‌پی", "azkivam": "ازکی‌وام", "torobpay": "ترب‌پی", "tara": "تارا", "demo": "پرداخت نمایشی محلی"}
	for _, id := range []string{"zibal", "zarinpal", "snappay", "digipay", "azkivam", "torobpay", "tara", "demo"} {
		p, ok := r.Provider(id)
		if !ok {
			continue
		}
		o := shop.GatewayOption{ID: id, Name: names[id], Available: p.Available(), CredentialFields: []string{"merchant"}}
		switch provider := p.(type) {
		case *Gateway:
			o.Sandbox = provider.sandbox
			if o.Sandbox {
				o.Name += " آزمایشی"
				o.Description = "محیط آزمایشی رسمی ارائه‌دهنده؛ بدون برداشت وجه"
				o.CredentialFields = []string{}
			}
		case *Demo:
			o.Sandbox = true
			o.Description = "شبیه‌ساز محلی پرداخت؛ بدون اتصال بانکی"
			o.CredentialFields = []string{}
		default:
			o.BNPL = true
			o.CredentialFields = []string{"username", "password"}
			switch id {
			case "tara":
				o.CredentialFields = append(o.CredentialFields, "serviceId")
			case "azkivam":
				o.CredentialFields = append(o.CredentialFields, "merchantId")
			default:
				o.CredentialFields = append(o.CredentialFields, "clientId", "clientSecret")
			}
			if id == "snappay" || id == "torobpay" {
				o.CredentialFields = append(o.CredentialFields, "base")
			}
			if !o.Available {
				o.Description = "این سرویس در محیط نمایشی قابل اتصال نیست."
			} else {
				o.Description = "نیازمند قرارداد و اطلاعات پذیرندگی تأییدشده سرویس اعتباری"
			}
		}
		result = append(result, o)
	}
	return result
}
func (r Registry) NormalizeGateway(g shop.Gateway) shop.Gateway {
	for _, o := range r.GatewayOptions() {
		if o.ID == g.ID {
			g.BNPL, g.Sandbox = o.BNPL, o.Sandbox
			if g.Name == "" {
				g.Name = o.Name
			}
			g.Description = o.Description
			if o.Sandbox {
				if g.ID == "demo" {
					g.Credential = "local-demo"
				} else {
					g.Credential = sandboxCredential
				}
			}
			break
		}
	}
	return g
}
