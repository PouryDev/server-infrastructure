package commerce

import (
	"context"

	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/google/uuid"
)

// ManagementOrder resolves notification links independently of list pagination.
func (s *Service) ManagementOrder(ctx context.Context, u shop.User, id string) (shop.Order, error) {
	if !u.CanManage() {
		return shop.Order{}, shop.ErrForbidden
	}
	parsed, err := uuid.Parse(id)
	if err != nil {
		return shop.Order{}, shop.ErrNotFound
	}
	return s.repo.Order(ctx, parsed.String(), false)
}
