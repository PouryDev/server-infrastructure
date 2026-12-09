package commerce

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

type wishlistRepo struct {
	Repository
	enabled bool
	byUser  map[string][]string
	items   []shop.Product
	locks   []string
	writes  int
}

func (r *wishlistRepo) Settings(context.Context, bool) (shop.Settings, error) {
	return shop.Settings{Modules: map[string]bool{"wishlist": r.enabled}}, nil
}
func (r *wishlistRepo) Products(context.Context) ([]shop.Product, error) { return r.items, nil }
func (r *wishlistRepo) ActiveProductIDs(_ context.Context, ids []string) ([]string, error) {
	out := []string{}
	for _, p := range r.items {
		if p.Active && slices.Contains(ids, p.ID) {
			out = append(out, p.ID)
		}
	}
	return out, nil
}
func (r *wishlistRepo) Atomic(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}
func (r *wishlistRepo) LockCustomer(_ context.Context, user string) error {
	r.locks = append(r.locks, user)
	return nil
}
func (r *wishlistRepo) Wishlist(_ context.Context, user string) ([]string, error) {
	return slices.Clone(r.byUser[user]), nil
}
func (r *wishlistRepo) SaveWishlist(_ context.Context, user string, ids []string) error {
	r.byUser[user] = slices.Clone(ids)
	r.writes++
	return nil
}

func TestWishlistOwnershipAndValidation(t *testing.T) {
	ctx := context.Background()
	r := &wishlistRepo{enabled: true, byUser: map[string][]string{}, items: []shop.Product{{ID: "coat", Active: true}, {ID: "shoe", Active: true}, {ID: "hidden"}}}
	s := New(r, nil, "https://shop.example")
	alice, bob := shop.User{ID: "alice"}, shop.User{ID: "bob"}
	if _, err := s.SaveWishlist(ctx, alice, []string{"shoe", "coat", "shoe"}); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Wishlist(ctx, alice); err != nil || !slices.Equal(got, []string{"shoe", "coat"}) {
		t.Fatalf("saved order/deduplication: %v, %v", got, err)
	}
	if got, err := s.Wishlist(ctx, bob); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("another customer read the wishlist: %v, %v", got, err)
	}
	if !slices.Equal(r.locks, []string{"alice"}) {
		t.Fatalf("replacement did not lock its customer: %v", r.locks)
	}
	for _, ids := range [][]string{{"missing"}, {"hidden"}, {""}, make([]string, 501)} {
		if _, err := s.SaveWishlist(ctx, alice, ids); !errors.Is(err, shop.ErrInvalid) {
			t.Fatalf("accepted invalid selection %v: %v", ids, err)
		}
	}
	if r.writes != 1 || !slices.Equal(r.byUser[alice.ID], []string{"shoe", "coat"}) {
		t.Fatal("invalid replacement modified the saved list")
	}
	r.items[0].Active = false
	if got, err := s.Wishlist(ctx, alice); err != nil || !slices.Equal(got, []string{"shoe"}) {
		t.Fatalf("unpublished product leaked: %v, %v", got, err)
	}
	if got, err := s.SaveWishlist(ctx, alice, []string{}); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("explicit clear: %v, %v", got, err)
	}
}

func TestWishlistRequiresIdentityAndEnabledModule(t *testing.T) {
	ctx := context.Background()
	r := &wishlistRepo{byUser: map[string][]string{}, items: []shop.Product{{ID: "coat", Active: true}}}
	s := New(r, nil, "https://shop.example")
	for _, u := range []shop.User{{}, {ID: "customer"}} {
		if _, err := s.Wishlist(ctx, u); !errors.Is(err, shop.ErrForbidden) {
			t.Fatalf("unauthorized read: %v", err)
		}
		if _, err := s.SaveWishlist(ctx, u, []string{"coat"}); !errors.Is(err, shop.ErrForbidden) {
			t.Fatalf("unauthorized write: %v", err)
		}
	}
	if r.writes != 0 || len(r.locks) != 0 {
		t.Fatal("disabled feature reached storage")
	}
}
