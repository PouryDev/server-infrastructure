package care

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

type reviewRepository struct {
	Repository
	product     shop.Product
	bought      bool
	lookupError error
	saved       []shop.Review
	audits      int
}

func (r *reviewRepository) Atomic(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}
func (r *reviewRepository) Product(context.Context, string) (shop.Product, error) {
	return r.product, nil
}
func (r *reviewRepository) Purchased(context.Context, string, string) (bool, error) {
	return r.bought, r.lookupError
}
func (r *reviewRepository) SaveReview(_ context.Context, v shop.Review) error {
	r.saved = append(r.saved, v)
	return nil
}
func (r *reviewRepository) Audit(context.Context, string, string, string) error {
	r.audits++
	return nil
}

func TestAllSignedInUsersCanSubmitModeratedReviewsWithServerOwnedIdentity(t *testing.T) {
	for _, bought := range []bool{false, true} {
		r := &reviewRepository{product: shop.Product{ID: "p", Active: true}, bought: bought}
		input := shop.Review{ID: "forged", ProductID: "p", UserID: "other", Author: "forged", Status: "published", VerifiedPurchase: !bought, Rating: 4, Title: "  عنوان  ", Body: "  تجربهٔ من  "}
		if err := New(r).Review(t.Context(), shop.User{ID: "customer", Name: "  کاربر  "}, input); err != nil {
			t.Fatal(err)
		}
		v := r.saved[0]
		if v.ID == "forged" || v.ID == "" || v.UserID != "customer" || v.Author != "کاربر" || v.Status != "pending" || v.VerifiedPurchase != bought || v.Title != "عنوان" || v.Body != "تجربهٔ من" || v.CreatedAt.IsZero() || r.audits != 1 {
			t.Fatalf("unsafe or incomplete review: %+v", v)
		}
	}
}

func TestReviewValidatesGuestContentProductAndPurchaseLookup(t *testing.T) {
	valid := shop.Review{ProductID: "p", Rating: 5, Title: "عنوان", Body: "متن"}
	for _, test := range []struct {
		name   string
		user   shop.User
		input  shop.Review
		active bool
		lookup error
		want   error
	}{
		{"guest", shop.User{}, valid, true, nil, shop.ErrForbidden},
		{"inactive", shop.User{ID: "u"}, valid, false, nil, shop.ErrNotFound},
		{"empty body", shop.User{ID: "u"}, shop.Review{ProductID: "p", Rating: 5, Title: "عنوان", Body: "  "}, true, nil, shop.ErrInvalid},
		{"bad rating", shop.User{ID: "u"}, shop.Review{ProductID: "p", Rating: 0, Title: "عنوان", Body: "متن"}, true, nil, shop.ErrInvalid},
		{"long body", shop.User{ID: "u"}, shop.Review{ProductID: "p", Rating: 5, Title: "عنوان", Body: strings.Repeat("م", 4001)}, true, nil, shop.ErrInvalid},
		{"lookup failure", shop.User{ID: "u"}, valid, true, shop.ErrConflict, shop.ErrConflict},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := &reviewRepository{product: shop.Product{ID: "p", Active: test.active}, lookupError: test.lookup}
			if err := New(r).Review(t.Context(), test.user, test.input); !errors.Is(err, test.want) || len(r.saved) != 0 {
				t.Fatalf("err=%v saved=%d", err, len(r.saved))
			}
		})
	}
	// Browser maxlength counts characters, not UTF-8 bytes.
	r := &reviewRepository{product: shop.Product{ID: "p", Active: true}}
	valid.Title = strings.Repeat("م", 200)
	valid.Body = strings.Repeat("م", 4000)
	if err := New(r).Review(t.Context(), shop.User{ID: "u"}, valid); err != nil {
		t.Fatal(err)
	}
	if r.saved[0].Author != "کاربر فروشگاه" || r.saved[0].VerifiedPurchase {
		t.Fatal("non-buyer mislabeled as a purchaser")
	}
}
