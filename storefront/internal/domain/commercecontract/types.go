// Package commercecontract defines the platform-independent Gapchi commerce v1 wire contract.
// Prices are integer currency units: Iranian rial (IRR), never toman.
package commercecontract

import (
	"encoding/json"
	"time"
)

const Version = "1"

type Extensions map[string]json.RawMessage
type Manifest struct {
	Version      string     `json:"version"`
	Name         string     `json:"name"`
	Currency     string     `json:"currency"`
	Capabilities []string   `json:"capabilities"`
	Extensions   Extensions `json:"extensions,omitempty"`
}
type Image struct {
	URL string `json:"url"`
	Alt string `json:"alt,omitempty"`
}
type Variant struct {
	ID             string            `json:"id"`
	SKU            string            `json:"sku,omitempty"`
	Title          string            `json:"title"`
	Price          int64             `json:"price"`
	CompareAtPrice int64             `json:"compare_at_price,omitempty"`
	Stock          int64             `json:"stock"`
	Attributes     map[string]string `json:"attributes,omitempty"`
	ImageURL       string            `json:"image_url,omitempty"`
	Extensions     Extensions        `json:"extensions,omitempty"`
}
type Product struct {
	ID            string            `json:"id"`
	Title         string            `json:"title"`
	Description   string            `json:"description"`
	URL           string            `json:"url"`
	Currency      string            `json:"currency"`
	Categories    []string          `json:"categories,omitempty"`
	Brand         string            `json:"brand,omitempty"`
	Images        []Image           `json:"images"`
	Variants      []Variant         `json:"variants"`
	Attributes    map[string]string `json:"attributes,omitempty"`
	ComplementIDs []string          `json:"complement_ids,omitempty"`
	Extensions    Extensions        `json:"extensions,omitempty"`
}
type CatalogPage struct {
	Version    string    `json:"version"`
	Products   []Product `json:"products"`
	NextCursor string    `json:"next_cursor"`
}
type ComplementResult struct {
	Products []Product `json:"products"`
}
type Line struct {
	ProductID string `json:"product_id"`
	VariantID string `json:"variant_id"`
	Quantity  int64  `json:"quantity"`
}
type CartRequest struct {
	CustomerRef    string `json:"customer_ref"`
	Lines          []Line `json:"lines"`
	IdempotencyKey string `json:"idempotency_key"`
}
type QuotedLine struct {
	Line
	Title        string `json:"title"`
	VariantTitle string `json:"variant_title,omitempty"`
	ImageURL     string `json:"image_url,omitempty"`
	UnitPrice    int64  `json:"unit_price"`
	Subtotal     int64  `json:"subtotal"`
}
type Quote struct {
	Lines      []QuotedLine `json:"lines"`
	Currency   string       `json:"currency"`
	Subtotal   int64        `json:"subtotal"`
	Total      int64        `json:"total"`
	Warnings   []string     `json:"warnings,omitempty"`
	Extensions Extensions   `json:"extensions,omitempty"`
}
type Checkout struct {
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expires_at"`
	Quote     Quote     `json:"quote"`
}
