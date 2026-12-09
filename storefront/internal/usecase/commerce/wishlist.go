package commerce

import (
	"context"
	"fmt"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

func (s *Service) Wishlist(ctx context.Context, u shop.User) ([]string, error) {
	if u.ID == "" {
		return nil, shop.ErrForbidden
	}
	settings, err := s.Settings(ctx)
	if err != nil {
		return nil, err
	}
	if !settings.Modules["wishlist"] {
		return nil, shop.ErrForbidden
	}
	ids, err := s.repo.Wishlist(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	// Previously selected products may have been unpublished or removed. Keep
	// the public response useful without exposing inactive catalog entries.
	activeIDs, err := s.repo.ActiveProductIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	active := map[string]bool{}
	for _, id := range activeIDs {
		active[id] = true
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if active[id] {
			out = append(out, id)
		}
	}
	return out, nil
}

func (s *Service) SaveWishlist(ctx context.Context, u shop.User, raw []string) ([]string, error) {
	if u.ID == "" {
		return nil, shop.ErrForbidden
	}
	ids, err := shop.WishlistIDs(raw)
	if err != nil {
		return nil, err
	}
	err = s.repo.Atomic(ctx, func(ctx context.Context) error {
		settings, err := s.repo.Settings(ctx, false)
		if err != nil {
			return err
		}
		if !settings.Modules["wishlist"] {
			return shop.ErrForbidden
		}
		if err = s.repo.LockCustomer(ctx, u.ID); err != nil {
			return err
		}
		activeIDs, err := s.repo.ActiveProductIDs(ctx, ids)
		if err != nil {
			return err
		}
		active := map[string]bool{}
		for _, id := range activeIDs {
			active[id] = true
		}
		for _, id := range ids {
			if !active[id] {
				return fmt.Errorf("%w: یکی از کالاهای انتخاب‌شده موجود نیست", shop.ErrInvalid)
			}
		}
		return s.repo.SaveWishlist(ctx, u.ID, ids)
	})
	return ids, err
}
