package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/PouryDev/storefront/internal/usecase/identity"
)

type registrationHTTPRepo struct {
	identity.Repository
	user    shop.User
	creates int
}

func (f *registrationHTTPRepo) UserByPhone(context.Context, string) (shop.User, error) {
	if f.user.ID != "" {
		return f.user, nil
	}
	return shop.User{}, shop.ErrNotFound
}
func (*registrationHTTPRepo) Allow(context.Context, string, int, time.Duration) (bool, error) {
	return true, nil
}
func (f *registrationHTTPRepo) CreateUser(_ context.Context, user shop.User) error {
	f.user = user
	f.creates++
	return nil
}
func (*registrationHTTPRepo) SaveSession(context.Context, string, string, string, time.Time) error {
	return nil
}
func TestRegistrationHTTPReturnsPrivateSessionAndRejectsRoleInjection(t *testing.T) {
	repo := &registrationHTTPRepo{}
	auth, err := identity.New(repo, nil, strings.Repeat("s", 32), false)
	if err != nil {
		t.Fatal(err)
	}
	server := New(Server{Auth: auth, Origin: fixtureOrigin})
	mux := http.NewServeMux()
	server.authenticationRoutes(mux)
	send := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), "POST", fixtureOrigin+"/api/auth/register", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		out := httptest.NewRecorder()
		mux.ServeHTTP(out, req)
		return out
	}
	rejected := send(`{"name":"مشتری","phone":"09121234567","password":"safe-password-123","role":"admin"}`)
	if rejected.Code != 400 || repo.creates != 0 {
		t.Fatal(rejected.Code, rejected.Body.String())
	}
	out := send(`{"name":"مشتری","phone":"09121234567","password":"safe-password-123"}`)
	if out.Code != 201 || repo.user.Role != "customer" || repo.creates != 1 {
		t.Fatal(out.Code, out.Body.String())
	}
	var payload struct {
		User shop.User `json:"user"`
		CSRF string    `json:"csrf"`
	}
	if err = json.Unmarshal(out.Body.Bytes(), &payload); err != nil || payload.CSRF == "" || payload.User.ID == "" {
		t.Fatal(payload, err)
	}
	if strings.Contains(out.Body.String(), "safe-password") || strings.Contains(out.Body.String(), "argon2") {
		t.Fatal("password leaked")
	}
	cookies := out.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteLaxMode || cookies[0].Path != "/" {
		t.Fatal(cookies)
	}
}
