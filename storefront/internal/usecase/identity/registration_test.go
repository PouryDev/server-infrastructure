package identity

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

type registrationRepo struct {
	Repository
	users       map[string]shop.User
	sessions    map[string]string
	createCalls int
	denied      bool
}

func (r *registrationRepo) UserByPhone(_ context.Context, phone string) (shop.User, error) {
	u, ok := r.users[phone]
	if !ok {
		return u, shop.ErrNotFound
	}
	return u, nil
}
func (r *registrationRepo) Allow(context.Context, string, int, time.Duration) (bool, error) {
	return !r.denied, nil
}
func (r *registrationRepo) CreateUser(_ context.Context, u shop.User) error {
	if _, ok := r.users[u.Phone]; ok {
		return shop.ErrConflict
	}
	r.users[u.Phone] = u
	r.createCalls++
	return nil
}
func (r *registrationRepo) SaveSession(_ context.Context, hash, user, csrf string, _ time.Time) error {
	r.sessions[hash] = user + ":" + csrf
	return nil
}
func (r *registrationRepo) ConsumeOTP(context.Context, string, string) (bool, error) {
	panic("disabled OTP must never consume a code")
}
func TestPasswordOnlyRegistrationAuthenticatesAndDoesNotElevateRoles(t *testing.T) {
	repo := &registrationRepo{users: map[string]shop.User{}, sessions: map[string]string{}}
	service, err := New(repo, nil, strings.Repeat("s", 32), false)
	if err != nil {
		t.Fatal(err)
	}
	if options := service.Options(); !options.Password || !options.Registration || options.OTP || options.Mock {
		t.Fatal(options)
	}
	if _, err = service.RequestOTP(t.Context(), "09121234567", "ip"); !errors.Is(err, shop.ErrForbidden) {
		t.Fatal(err)
	}
	u, token, csrf, err := service.Register(t.Context(), "مشتری نمونه", "۰۹۱۲۱۲۳۴۵۶۷", "test-password-123", "ip")
	if err != nil || u.Role != "customer" || u.Name != "مشتری نمونه" || len(token) != 64 || len(csrf) != 64 || u.PasswordHash == "" || u.PasswordHash == "test-password-123" {
		t.Fatal(u, err)
	}
	if len(repo.sessions) != 1 || repo.createCalls != 1 {
		t.Fatal(repo)
	}
	authenticated, _, _, err := service.Authenticate(t.Context(), u.Phone, "test-password-123", "", "ip")
	if err != nil || authenticated.ID != u.ID {
		t.Fatal(authenticated, err)
	}
	if _, _, _, err = service.Register(t.Context(), "نام تازه", u.Phone, "different-password", "ip"); !errors.Is(err, shop.ErrConflict) || repo.createCalls != 1 {
		t.Fatal(err)
	}
	if _, _, _, err = service.Authenticate(t.Context(), u.Phone, "", "123456", "ip"); !errors.Is(err, shop.ErrForbidden) {
		t.Fatal(err)
	}
}
func TestRegistrationRefusesOTPModeAndInvalidOrRateLimitedInput(t *testing.T) {
	repo := &registrationRepo{users: map[string]shop.User{}, sessions: map[string]string{}}
	service, err := New(repo, nil, strings.Repeat("s", 32), true)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err = service.Register(t.Context(), "نام نمونه", "09121234567", "long-password", "ip"); !errors.Is(err, shop.ErrForbidden) {
		t.Fatal(err)
	}
	service.Demo = false
	if _, _, _, err = service.Register(t.Context(), "x", "09121234567", "short", "ip"); !errors.Is(err, shop.ErrInvalid) {
		t.Fatal(err)
	}
	repo.denied = true
	if _, _, _, err = service.Register(t.Context(), "نام نمونه", "09121234567", "long-password", "ip"); err == nil || repo.createCalls != 0 {
		t.Fatal(err)
	}
}

func TestPasswordPolicyCountsUnicodeCharacters(t *testing.T) {
	if validPassword("رمزکوتاه") || !validPassword(strings.Repeat("ر", 10)) || !validPassword(strings.Repeat("ر", 128)) || validPassword(strings.Repeat("ر", 129)) {
		t.Fatal("password policy must count characters, not bytes")
	}
}

type phoneLoginRepo struct {
	registrationRepo
	keys []string
}

func (r *phoneLoginRepo) Allow(ctx context.Context, key string, max int, window time.Duration) (bool, error) {
	r.keys = append(r.keys, key)
	return r.registrationRepo.Allow(ctx, key, max, window)
}
func TestPhoneFormatsAuthenticateTheSameAccountAndShareRateLimit(t *testing.T) {
	repo := &phoneLoginRepo{registrationRepo: registrationRepo{users: map[string]shop.User{}, sessions: map[string]string{}}}
	service, err := New(repo, nil, strings.Repeat("s", 32), false)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := service.Hasher.Hash("same-test-password")
	if err != nil {
		t.Fatal(err)
	}
	repo.users["+989350539376"] = shop.User{ID: "same-customer", Phone: "+989350539376", PasswordHash: hash, Role: "customer"}
	for _, raw := range []string{"09350539376", "+989350539376", "۰۰۹۸۹۳۵۰۵۳۹۳۷۶", "\u2066+989350539376\u2069"} {
		user, token, _, err := service.Authenticate(t.Context(), raw, "same-test-password", "", "ip")
		if err != nil || user.ID != "same-customer" || token == "" {
			t.Fatalf("sign in with %q: %v", raw, err)
		}
	}
	for _, key := range repo.keys {
		if key != "login:"+Hash("ip")+":+989350539376" {
			t.Fatal("phone formats split the login rate limit")
		}
	}
	if len(repo.users) != 1 || repo.createCalls != 0 {
		t.Fatal("login created another account")
	}
}
