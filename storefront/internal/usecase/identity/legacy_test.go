package identity

import (
	"context"
	"strings"
	"testing"

	"github.com/PouryDev/storefront/internal/domain/shop"
	"golang.org/x/crypto/bcrypt"
)

type legacyRepo struct {
	registrationRepo
	upgrades int
}

func (r *legacyRepo) UserByLogin(_ context.Context, alias string) (shop.User, error) {
	if alias == "@legacy" {
		return r.users["+989121234567"], nil
	}
	return shop.User{}, shop.ErrNotFound
}
func (r *legacyRepo) UpgradePasswordHash(_ context.Context, id, previous, next string) error {
	u := r.users["+989121234567"]
	if u.ID != id || u.PasswordHash != previous {
		return shop.ErrConflict
	}
	u.PasswordHash = next
	r.users[u.Phone] = u
	r.upgrades++
	return nil
}
func TestLaravelPasswordAndUsernameUpgradeWithoutReset(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("old123"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	laravel := "$2y$" + string(hash)[4:]
	r := &legacyRepo{registrationRepo: registrationRepo{users: map[string]shop.User{"+989121234567": {ID: "legacy-1", Phone: "+989121234567", Role: "customer", PasswordHash: laravel}}, sessions: map[string]string{}}}
	s, err := New(r, nil, strings.Repeat("s", 32), false)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err = s.Authenticate(t.Context(), "@legacy", "wrong", "", "ip"); err == nil || r.upgrades != 0 {
		t.Fatal("incorrect password changed credentials")
	}
	u, token, _, err := s.Authenticate(t.Context(), "@LEGACY", "old123", "", "ip")
	if err != nil || u.ID != "legacy-1" || token == "" || r.upgrades != 1 {
		t.Fatal("legacy username/password login failed", err)
	}
	if !strings.HasPrefix(r.users[u.Phone].PasswordHash, "$argon2id$") {
		t.Fatal("legacy hash was not upgraded")
	}
	if _, _, _, err = s.Authenticate(t.Context(), "09121234567", "old123", "", "ip"); err != nil || r.upgrades != 1 {
		t.Fatal("upgraded phone login failed", err)
	}
	if _, _, _, err = s.Authenticate(t.Context(), "@legacy", "", "123456", "ip"); err == nil {
		t.Fatal("username must not enter phone OTP flow")
	}
	if _, _, _, err = s.Authenticate(t.Context(), "@missing", "old123", "", "ip"); err == nil {
		t.Fatal("unknown alias authenticated")
	}
}
