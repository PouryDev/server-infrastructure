package commerce

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"

	contract "github.com/PouryDev/storefront/internal/domain/commercecontract"
	"github.com/PouryDev/storefront/internal/domain/shop"
)

// AssistantCatalogStore pages the entire catalog; the seller's bounded product list is not a feed.
type AssistantCatalogStore interface {
	AssistantCatalogPage(context.Context, string, int) ([]shop.Product, string, error)
}

func (s *Service) AssistantManifest(ctx context.Context) (contract.Manifest, error) {
	settings, err := s.Settings(ctx)
	return contract.Manifest{Version: contract.Version, Name: settings.Name, Currency: "IRR", Capabilities: []string{"catalog", "cart.quote", "checkout", "products.complements"}, Extensions: contract.Extensions{"ir.storefront.checkout": json.RawMessage(`{"login_required_at_checkout":true,"guest_cart":true,"shipping_calculated_at_checkout":true}`)}}, err
}

func (s *Service) AssistantCatalog(ctx context.Context, cursor string, limit int) (contract.CatalogPage, error) {
	page := contract.CatalogPage{Version: contract.Version, Products: []contract.Product{}}
	if limit < 1 || limit > 100 || len(cursor) > 512 {
		return page, shop.ErrInvalid
	}
	repo, ok := s.repo.(AssistantCatalogStore)
	if !ok {
		return page, fmt.Errorf("assistant catalog repository unavailable")
	}
	products, next, err := repo.AssistantCatalogPage(ctx, cursor, limit)
	if err != nil {
		return page, err
	}
	for _, product := range products {
		if product.Active {
			page.Products = append(page.Products, s.assistantProduct(product))
		}
	}
	page.NextCursor = next
	return page, nil
}

func (s *Service) AssistantProduct(ctx context.Context, id string) (contract.Product, error) {
	products, err := s.ProductsByIDs(ctx, []string{id})
	if err != nil {
		return contract.Product{}, err
	}
	if len(products) == 0 {
		return contract.Product{}, shop.ErrNotFound
	}
	return s.assistantProduct(products[0]), nil
}

// AssistantComplements returns only links deliberately configured by the merchant.
func (s *Service) AssistantComplements(ctx context.Context, id string) (contract.ComplementResult, error) {
	result := contract.ComplementResult{Products: []contract.Product{}}
	p, err := s.repo.Product(ctx, id)
	if err != nil {
		return result, err
	}
	if !p.Active {
		return result, shop.ErrNotFound
	}
	products, err := s.ProductsByIDs(ctx, p.ComplementProductIDs)
	if err != nil {
		return result, err
	}
	for _, related := range products {
		if related.ID == p.ID {
			continue
		}
		available := false
		for _, v := range related.Variants {
			available = available || v.Stock > 0
		}
		if available {
			result.Products = append(result.Products, s.assistantProduct(related))
		}
	}
	return result, nil
}

func (s *Service) assistantImage(path string) string {
	if !strings.HasPrefix(path, "/assets/") && !strings.HasPrefix(path, "/media/") {
		return ""
	}
	return s.origin + path
}

func (s *Service) assistantProduct(p shop.Product) contract.Product {
	product := contract.Product{ID: p.ID, Title: p.Name, Description: p.Description, URL: s.origin + "/products/" + url.PathEscape(p.Slug), Currency: "IRR", Brand: p.Brand, Categories: slices.Clone(p.CategoryPath), Attributes: maps.Clone(p.Specs), Images: []contract.Image{}, Variants: []contract.Variant{}, ComplementIDs: slices.Clone(p.ComplementProductIDs)}
	if len(product.Categories) == 0 && p.Category != "" {
		product.Categories = []string{p.Category}
	}
	seen := map[string]bool{}
	for _, image := range append([]string{p.Image}, p.Images...) {
		if imageURL := s.assistantImage(image); imageURL != "" && !seen[imageURL] {
			product.Images = append(product.Images, contract.Image{URL: imageURL, Alt: p.Name})
			seen[imageURL] = true
		}
	}
	for _, v := range p.Variants {
		attributes := map[string]string{}
		for _, attribute := range p.Attributes {
			for _, option := range attribute.Options {
				if option.ID == v.Attributes[attribute.ID] {
					attributes[attribute.Name] = option.Value
				}
			}
		}
		if v.Size != "" {
			attributes["سایز"] = v.Size
		}
		if v.ColorName != "" {
			attributes["رنگ"] = v.ColorName
		}
		product.Variants = append(product.Variants, contract.Variant{ID: v.ID, SKU: v.SKU, Title: p.VariantLabel(v), Price: v.Price, CompareAtPrice: v.OldPrice, Stock: int64(v.Stock), Attributes: attributes, ImageURL: s.assistantImage(v.Image)})
	}
	if len(p.Attachments) > 0 {
		raw, _ := json.Marshal(p.Attachments)
		product.Extensions = contract.Extensions{"ir.storefront.attachments": raw}
	}
	return product
}

// AssistantQuote is a guest-safe merchandise quote. It never reserves stock or creates an order.
// Checkout remains authoritative for address, shipping, eligible discounts and payment.
func (s *Service) AssistantQuote(ctx context.Context, request contract.CartRequest) (contract.Quote, error) {
	quote := contract.Quote{Lines: []contract.QuotedLine{}, Currency: "IRR", Warnings: []string{"هزینه ارسال و تخفیف‌های قابل استفاده در مرحله تکمیل سفارش محاسبه می‌شود؛ ثبت سفارش و پرداخت به ورود نیاز دارد."}}
	if len(request.Lines) > 50 || len(request.CustomerRef) > 200 || request.CustomerRef == "" || len(request.IdempotencyKey) > 200 {
		return quote, shop.ErrInvalid
	}
	seen := map[string]bool{}
	productIDs := make([]string, 0, len(request.Lines))
	for _, line := range request.Lines {
		if line.ProductID == "" || len(line.ProductID) > 100 || line.VariantID == "" || len(line.VariantID) > 100 || line.Quantity < 1 || line.Quantity > 100 || seen[line.VariantID] {
			return quote, shop.ErrInvalid
		}
		seen[line.VariantID] = true
		productIDs = append(productIDs, line.ProductID)
	}
	products, err := s.ProductsByIDs(ctx, productIDs)
	if err != nil {
		return quote, err
	}
	byID := make(map[string]shop.Product, len(products))
	for _, p := range products {
		byID[p.ID] = p
	}
	for _, line := range request.Lines {
		p, ok := byID[line.ProductID]
		if !ok {
			return quote, shop.ErrNotFound
		}
		variant, err := p.Variant(line.VariantID)
		if err != nil {
			return quote, err
		}
		if int64(variant.Stock) < line.Quantity || variant.Price < 0 || variant.Price > 1_000_000_000_000 {
			return quote, fmt.Errorf("%w: موجودی یا قیمت محصول تغییر کرده است؛ گزینه‌های محصول را دوباره بررسی کنید", shop.ErrConflict)
		}
		for _, rule := range p.Attachments {
			if rule.Min > 0 {
				quote.Warnings = append(quote.Warnings, "برای «"+p.Name+"» فایل مورد نیاز را در فروشگاه بارگذاری کنید.")
				break
			}
		}
		image := variant.Image
		if image == "" {
			image = p.Image
		}
		quoted := contract.QuotedLine{Line: line, Title: p.Name, VariantTitle: p.VariantLabel(variant), ImageURL: s.assistantImage(image), UnitPrice: variant.Price, Subtotal: variant.Price * line.Quantity}
		quote.Lines = append(quote.Lines, quoted)
		quote.Subtotal += quoted.Subtotal
	}
	quote.Total = quote.Subtotal
	return quote, nil
}
