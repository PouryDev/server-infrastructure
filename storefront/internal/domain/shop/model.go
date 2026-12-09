// Package shop contains framework-independent commerce rules. All money is integer IRR.
package shop

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

var ErrInvalid = errors.New("اطلاعات واردشده معتبر نیست")
var ErrForbidden = errors.New("دسترسی به این بخش ندارید")
var ErrNotFound = errors.New("مورد درخواستی پیدا نشد")
var ErrConflict = errors.New("اطلاعات تغییر کرده است؛ دوباره تلاش کنید")

type User struct {
	ID           string `json:"id"`
	Phone        string `json:"phone"`
	Name         string `json:"name"`
	Role         string `json:"role"`
	PasswordHash string `json:"-"`
}

func (u User) CanManage() bool { return u.Role == "seller" || u.Role == "admin" }

var phoneRE = regexp.MustCompile(`^\+989[0-9]{9}$`)

func Phone(raw string) (string, error) {
	// Copied RTL phone numbers may include bidi marks or non-breaking spaces.
	raw = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, raw)
	raw = strings.NewReplacer("۰", "0", "۱", "1", "۲", "2", "۳", "3", "۴", "4", "۵", "5", "۶", "6", "۷", "7", "۸", "8", "۹", "9", "٠", "0", "١", "1", "٢", "2", "٣", "3", "٤", "4", "٥", "5", "٦", "6", "٧", "7", "٨", "8", "٩", "9", " ", "", "-", "", "(", "", ")", "").Replace(strings.TrimSpace(raw))
	if strings.HasPrefix(raw, "0098") {
		raw = "+98" + raw[4:]
	}
	if strings.HasPrefix(raw, "09") {
		raw = "+98" + raw[1:]
	}
	if strings.HasPrefix(raw, "989") {
		raw = "+" + raw
	}
	if !phoneRE.MatchString(raw) {
		return "", fmt.Errorf("%w: شماره موبایل ایران را وارد کنید", ErrInvalid)
	}
	return raw, nil
}

type AttachmentRule struct {
	ID       string   `json:"id"`
	Label    string   `json:"label"`
	Min      int      `json:"min"`
	Max      int      `json:"max"`
	MaxBytes int64    `json:"maxBytes"`
	Types    []string `json:"types"`
	PerUnit  bool     `json:"perUnit"`
	Help     string   `json:"help"`
}

func (a AttachmentRule) Validate() error {
	if a.ID == "" || a.Label == "" || a.Min < 0 || a.Max < a.Min || a.Max > 20 || a.MaxBytes < 1 || a.MaxBytes > 20<<20 || len(a.Types) == 0 {
		return ErrInvalid
	}
	return nil
}

type Variant struct {
	Attributes map[string]string `json:"attributes,omitempty"`
	Color      string            `json:"color,omitempty"`
	ColorName  string            `json:"colorName,omitempty"`
	Size       string            `json:"size,omitempty"`
	Image      string            `json:"image,omitempty"`
	OldPrice   int64             `json:"oldPrice,omitempty"`

	StockChange *int `json:"stockChange,omitempty"`

	ID    string `json:"id"`
	Name  string `json:"name"`
	SKU   string `json:"sku"`
	Price int64  `json:"price"`
	Stock int    `json:"stock"`
}
type Product struct {
	// ComplementProductIDs are merchant-curated additions, never inferred compatibility claims.
	ComplementProductIDs []string           `json:"complementProductIds,omitempty"`
	Attributes           []ProductAttribute `json:"attributes,omitempty"`
	CategoryID           string             `json:"categoryId,omitempty"`
	CategoryPath         []string           `json:"categoryPath,omitempty"`
	BrandID              *string            `json:"brandId"`
	BrandIDExplicit      bool               `json:"-"`
	Tags                 []string           `json:"tags"`
	Brand                string             `json:"brand,omitempty"`
	Guarantee            string             `json:"guarantee,omitempty"`
	WeightGrams          int                `json:"weightGrams,omitempty"`
	Images               []string           `json:"images,omitempty"`
	Specs                map[string]string  `json:"specs,omitempty"`
	CreatedAt            time.Time          `json:"createdAt,omitempty"`
	UpdatedAt            time.Time          `json:"updatedAt,omitempty"`

	ID          string           `json:"id"`
	Slug        string           `json:"slug"`
	Name        string           `json:"name"`
	Category    string           `json:"category"`
	Description string           `json:"description"`
	Image       string           `json:"image"`
	Badge       string           `json:"badge"`
	Active      bool             `json:"active"`
	Variants    []Variant        `json:"variants"`
	Attachments []AttachmentRule `json:"attachments"`
}

func (p Product) Variant(id string) (Variant, error) {
	for _, v := range p.Variants {
		if v.ID == id {
			return v, nil
		}
	}
	return Variant{}, ErrNotFound
}
func (p Product) Validate() error {
	if len(p.ComplementProductIDs) > 12 {
		return ErrInvalid
	}
	complements := map[string]bool{}
	for _, id := range p.ComplementProductIDs {
		if id == "" || id == p.ID || len(id) > 100 || complements[id] {
			return ErrInvalid
		}
		complements[id] = true
	}
	if p.Category != "" && !meaningfulTaxonomyName(p.Category) || p.Brand != "" && !meaningfulTaxonomyName(p.Brand) {
		return ErrInvalid
	}
	if err := ValidateCatalogLabels(p.CategoryPath, 16); err != nil {
		return err
	}
	if len(p.CategoryID) > 100 || p.BrandID != nil && (len(*p.BrandID) > 100 || *p.BrandID == "") {
		return ErrInvalid
	}
	if err := ValidateCatalogLabels(p.Tags, 50); err != nil {
		return err
	}
	if err := p.ValidateAttributes(); err != nil {
		return err
	}
	if err := p.ValidateDetails(); err != nil {
		return err
	}
	if p.ID == "" || !regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,99}$`).MatchString(p.Slug) || len(p.Name) > 300 || p.Name == "" || len(p.Variants) == 0 || len(p.Variants) > 100 || (!strings.HasPrefix(p.Image, "/assets/") && !strings.HasPrefix(p.Image, "/media/") && p.Image != "") {
		return ErrInvalid
	}
	seen := map[string]bool{}
	for _, v := range p.Variants {
		// Drafts may retain a source price below the selling minimum; publication still requires a valid price.
		draftPrice := !p.Active && v.Price >= 0
		if v.ID == "" || seen[v.ID] || (v.Price < 10000 && !draftPrice) || v.Price > 1_000_000_000_000 || v.Stock < 0 || v.Stock > 1_000_000 || (v.StockChange != nil && (*v.StockChange < -1_000_000 || *v.StockChange > 1_000_000)) {
			return ErrInvalid
		}
		seen[v.ID] = true
	}
	for _, a := range p.Attachments {
		if err := a.Validate(); err != nil {
			return err
		}
	}
	return nil
}

type BNPLPolicy struct {
	Mode     string   `json:"mode"`
	Products []string `json:"products"`
	Variants []string `json:"variants"`
}

func (p BNPLPolicy) Allows(product, variant string) bool {
	found := slices.Contains(p.Products, product) || slices.Contains(p.Variants, variant)
	switch p.Mode {
	case "all", "":
		return true
	case "whitelist":
		return found
	case "blacklist":
		return !found
	default:
		return false
	}
}

type Gateway struct {
	CredentialUpdates map[string]string `json:"credentialUpdates,omitempty"`
	ClearCredential   bool              `json:"clearCredential,omitempty"`
	Description       string            `json:"description,omitempty"`

	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Enabled    bool       `json:"enabled"`
	BNPL       bool       `json:"bnpl"`
	Sandbox    bool       `json:"sandbox,omitempty"`
	Credential string     `json:"credential,omitempty"`
	Policy     BNPLPolicy `json:"policy"`
	Configured bool       `json:"configured"`
}
type Settings struct {
	ReturnPolicy       ReturnPolicy              `json:"returnPolicy,omitempty"`
	Announcement       string                    `json:"announcement,omitempty"`
	Promotions         []CatalogPromotion        `json:"promotions,omitempty"`
	Description        string                    `json:"description,omitempty"`
	SocialLinks        []ContentLink             `json:"socialLinks,omitempty"`
	ContentPages       map[string]ContentPage    `json:"contentPages,omitempty"`
	OrderNotifications OrderNotificationSettings `json:"orderNotifications,omitzero"`
	EnamadHTML         string                    `json:"enamadHtml"`
	Theme              Theme                     `json:"theme"`
	Banners            []PromoBanner             `json:"banners"`
	Collections        []Collection              `json:"collections"`
	SnappShop          MarketplaceSettings       `json:"snappshop"`
	DeliveryMethods    []DeliveryMethod          `json:"deliveryMethods"`
	Torob              TorobSettings             `json:"torob"`

	Revision                  int             `json:"revision"`
	Name                      string          `json:"name"`
	Logo                      string          `json:"logo"`
	Modules                   map[string]bool `json:"modules"`
	Gateways                  []Gateway       `json:"gateways"`
	GapchiURL                 string          `json:"gapchiUrl"`
	GapchiChannel             string          `json:"gapchiChannel"`
	GapchiIdentitySecret      string          `json:"gapchiIdentitySecret,omitempty"`
	GapchiIdentityConfigured  bool            `json:"gapchiIdentityConfigured"`
	ClearGapchiIdentitySecret bool            `json:"clearGapchiIdentitySecret,omitempty"`
	Shipping                  int64           `json:"shipping"`
	FreeShipping              int64           `json:"freeShipping"`
}

func (s Settings) Public() Settings {
	s.OrderNotifications = OrderNotificationSettings{}
	s.EnamadHTML, _ = SanitizeEnamad(s.EnamadHTML)
	s.GapchiIdentityConfigured = s.GapchiIdentitySecret != ""
	s.GapchiIdentitySecret = ""
	s.ClearGapchiIdentitySecret = false
	s.Gateways = append([]Gateway(nil), s.Gateways...)
	s.Torob.Configured = s.Torob.WebhookToken != ""
	s.Torob.WebhookToken = ""
	s.Torob.ClearToken = false
	s.SnappShop.Configured = s.SnappShop.Token != ""
	s.SnappShop.Token = ""
	s.SnappShop.ClearToken = false
	for i := range s.Gateways {
		s.Gateways[i].Configured = s.Gateways[i].Credential != ""
		s.Gateways[i].Credential = ""
		s.Gateways[i].CredentialUpdates = nil
		s.Gateways[i].ClearCredential = false
	}
	return s
}

type Discount struct {
	Categories   []string `json:"categories"`
	Tags         []string `json:"tags"`
	MinQuantity  int      `json:"minQuantity"`
	BuyQuantity  int      `json:"buyQuantity"`
	FreeQuantity int      `json:"freeQuantity"`

	ID          string    `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Kind        string    `json:"kind"`
	Value       int64     `json:"value"`
	Cap         int64     `json:"cap"`
	MinSubtotal int64     `json:"minSubtotal"`
	Products    []string  `json:"products"`
	Variants    []string  `json:"variants"`
	Phones      []string  `json:"phones"`
	StartsAt    time.Time `json:"startsAt"`
	EndsAt      time.Time `json:"endsAt"`
	Limit       int       `json:"limit"`
	PerCustomer int       `json:"perCustomer"`
	FirstOrder  bool      `json:"firstOrder"`
	Automatic   bool      `json:"automatic"`
	Active      bool      `json:"active"`
	Stackable   bool      `json:"stackable"`
}
type CartLine struct {
	ProductID   string   `json:"productId"`
	VariantID   string   `json:"variantId"`
	Quantity    int      `json:"quantity"`
	Attachments []string `json:"attachments"`
}
type OrderLine struct {
	CategoryPath []string `json:"categoryPath,omitempty"`
	Tags         []string `json:"tags,omitempty"`
	Slug         string   `json:"slug"`
	Category     string   `json:"category,omitempty"`
	Brand        string   `json:"brand,omitempty"`

	ProductID   string           `json:"productId"`
	VariantID   string           `json:"variantId"`
	Name        string           `json:"name"`
	Variant     string           `json:"variant"`
	Price       int64            `json:"price"`
	Quantity    int              `json:"quantity"`
	Attachments []string         `json:"attachments"`
	Rules       []AttachmentRule `json:"rules"`
}
type Quote struct {
	Delivery        DeliveryQuote   `json:"delivery"`
	DeliveryOptions []DeliveryQuote `json:"deliveryOptions"`

	Lines     []OrderLine `json:"lines"`
	Subtotal  int64       `json:"subtotal"`
	Discount  int64       `json:"discount"`
	Shipping  int64       `json:"shipping"`
	Total     int64       `json:"total"`
	Campaigns []string    `json:"campaigns"`
	Gateways  []Gateway   `json:"gateways"`
}

func (d Discount) Amount(q Quote, phone string, now time.Time, uses, customerUses, priorOrders int) int64 {
	if !d.Active || now.Before(d.StartsAt) || (!d.EndsAt.IsZero() && !now.Before(d.EndsAt)) || q.Subtotal < d.MinSubtotal || (d.Limit > 0 && uses >= d.Limit) || (d.PerCustomer > 0 && customerUses >= d.PerCustomer) || (d.FirstOrder && priorOrders > 0) || (len(d.Phones) > 0 && !slices.Contains(d.Phones, phone)) {
		return 0
	}
	eligible := int64(0)
	eligibleQty := 0
	eligibleLines := []OrderLine{}
	for _, l := range q.Lines {
		if d.MatchesLine(l) {
			eligible += l.Price * int64(l.Quantity)
			eligibleQty += l.Quantity
			eligibleLines = append(eligibleLines, l)
		}
	}
	if eligible == 0 || eligibleQty < d.MinQuantity {
		return 0
	}
	var amount int64
	switch d.Kind {
	case "buy_x_get_y":
		if d.BuyQuantity < 1 || d.FreeQuantity < 1 {
			return 0
		}
		remaining := eligibleQty / (d.BuyQuantity + d.FreeQuantity) * d.FreeQuantity
		slices.SortFunc(eligibleLines, func(a, b OrderLine) int {
			if a.Price < b.Price {
				return -1
			}
			if a.Price > b.Price {
				return 1
			}
			return 0
		})
		for _, line := range eligibleLines {
			n := min(remaining, line.Quantity)
			amount += line.Price * int64(n)
			remaining -= n
			if remaining == 0 {
				break
			}
		}
	case "percent":
		if d.Value < 0 || d.Value > 100 {
			return 0
		}
		amount = eligible * d.Value / 100
	case "fixed":
		amount = d.Value
	case "shipping":
		amount = q.Shipping
	default:
		return 0
	}
	if d.Cap > 0 && amount > d.Cap {
		amount = d.Cap
	}
	if amount < 0 {
		return 0
	}
	return min(amount, eligible+q.Shipping)
}

type Address struct {
	Name     string `json:"name"`
	Phone    string `json:"phone"`
	Province string `json:"province"`
	City     string `json:"city"`
	Street   string `json:"street"`
	Postal   string `json:"postal"`
}
type Order struct {
	LegacySource string   `json:"legacySource,omitempty"`
	Shipment     Shipment `json:"shipment"`
	CustomerNote string   `json:"customerNote,omitempty"`

	PaymentURL string `json:"paymentUrl,omitempty"`

	GatewayConfig Gateway           `json:"-"`
	Callback      map[string]string `json:"callback,omitempty"`

	ID            string    `json:"id"`
	UserID        string    `json:"userId"`
	Phone         string    `json:"phone"`
	Status        string    `json:"status"`
	PaymentStatus string    `json:"paymentStatus"`
	Gateway       string    `json:"gateway"`
	Authority     string    `json:"authority"`
	Reference     string    `json:"reference"`
	Quote         Quote     `json:"quote"`
	Address       Address   `json:"address"`
	CreatedAt     time.Time `json:"createdAt"`
	ExpiresAt     time.Time `json:"expiresAt"`
	Key           string    `json:"-"`
}
type Upload struct {
	ID        string    `json:"id"`
	UserID    string    `json:"userId"`
	ProductID string    `json:"productId"`
	VariantID string    `json:"variantId"`
	RuleID    string    `json:"ruleId"`
	Name      string    `json:"name"`
	MIME      string    `json:"mime"`
	Size      int64     `json:"size"`
	CreatedAt time.Time `json:"createdAt"`
}
type Event struct {
	Kind      string    `json:"kind"`
	ProductID string    `json:"productId"`
	Session   string    `json:"session"`
	Source    string    `json:"source"`
	Campaign  string    `json:"campaign"`
	At        time.Time `json:"at"`
}
type Metric struct {
	Label string `json:"label"`
	Value int64  `json:"value"`
}
type Analytics struct {
	Visitors  int64    `json:"visitors"`
	Views     int64    `json:"views"`
	Adds      int64    `json:"adds"`
	Checkouts int64    `json:"checkouts"`
	Orders    int64    `json:"orders"`
	Paid      int64    `json:"paid"`
	Revenue   int64    `json:"revenue"`
	Discounts int64    `json:"discounts"`
	Daily     []Metric `json:"daily"`
	Products  []Metric `json:"products"`
	Campaigns []Metric `json:"campaigns"`
	Gateways  []Metric `json:"gateways"`
}
