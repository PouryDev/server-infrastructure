package commerce

import (
	"context"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

func (s *Service) CustomerOrderPageFiltered(ctx context.Context, u shop.User, page int, status string) ([]shop.Order, error) {
	if status == "" || status == "all" {
		return s.CustomerOrderPage(ctx, u, page)
	}
	if u.ID == "" {
		return nil, shop.ErrForbidden
	}
	if page < 1 || page > 10000 {
		return nil, shop.ErrInvalid
	}
	switch status {
	case "awaiting_payment", "processing", "completed", "canceled", "payment_failed", "expired":
	default:
		return nil, shop.ErrInvalid
	}
	repo, ok := s.repo.(interface {
		CustomerFilteredOrderPage(context.Context, string, int, int, string) ([]shop.Order, error)
	})
	if !ok {
		return nil, shop.ErrNotFound
	}
	return repo.CustomerFilteredOrderPage(ctx, u.ID, (page-1)*25, 26, status)
}
