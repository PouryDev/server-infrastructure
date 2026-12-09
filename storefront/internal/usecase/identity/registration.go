package identity

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/google/uuid"
)

type Options struct {
	Password     bool `json:"password"`
	Registration bool `json:"registration"`
	OTP          bool `json:"otp"`
	Mock         bool `json:"mock"`
}

func (s *Service) OTPAvailable() bool {
	if s.Demo {
		return true
	}
	if s.SMS == nil {
		return false
	}
	if provider, ok := s.SMS.(interface{ Configured() bool }); ok {
		return provider.Configured()
	}
	return true
}

func (s *Service) Options() Options {
	available := s.OTPAvailable()
	return Options{Password: true, Registration: !available, OTP: available, Mock: s.Demo}
}

type registrationStore interface {
	CreateUser(context.Context, shop.User) error
}
type registrationTransaction interface {
	Atomic(context.Context, func(context.Context) error) error
}

func validPassword(password string) bool {
	length := utf8.RuneCountInString(password)
	return length >= 10 && length <= 128 && len(password) <= 512
}

func (s *Service) Register(ctx context.Context, name, raw, password, ip string) (shop.User, string, string, error) {
	if s.OTPAvailable() {
		return shop.User{}, "", "", fmt.Errorf("%w: برای ساخت حساب ابتدا شماره همراه را با کد پیامکی تأیید کنید", shop.ErrForbidden)
	}
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) < 2 || utf8.RuneCountInString(name) > 120 || strings.ContainsFunc(name, unicode.IsControl) || !validPassword(password) {
		return shop.User{}, "", "", fmt.Errorf("%w: نام کامل و رمز عبور بین ۱۰ تا ۱۲۸ نویسه لازم است", shop.ErrInvalid)
	}
	phone, err := shop.Phone(raw)
	if err != nil {
		return shop.User{}, "", "", err
	}
	for _, limit := range []struct {
		key     string
		maximum int
	}{{"register:ip:" + Hash(ip), 10}, {"register:phone:" + phone, 5}} {
		ok, e := s.Repo.Allow(ctx, limit.key, limit.maximum, time.Hour)
		if e != nil {
			return shop.User{}, "", "", e
		}
		if !ok {
			return shop.User{}, "", "", fmt.Errorf("تعداد تلاش‌های ثبت‌نام زیاد است؛ کمی بعد تلاش کنید")
		}
	}
	if _, e := s.Repo.UserByPhone(ctx, phone); e == nil {
		return shop.User{}, "", "", fmt.Errorf("%w: حسابی با این شماره وجود دارد؛ وارد حساب شوید", shop.ErrConflict)
	} else if e != shop.ErrNotFound {
		return shop.User{}, "", "", e
	}
	creator, ok := s.Repo.(registrationStore)
	if !ok {
		return shop.User{}, "", "", shop.ErrForbidden
	}
	hash, err := s.Hasher.Hash(password)
	if err != nil {
		return shop.User{}, "", "", err
	}
	u := shop.User{ID: uuid.NewString(), Name: name, Phone: phone, Role: "customer", PasswordHash: hash}
	plain, csrf := token(), token()
	create := func(ctx context.Context) error {
		if err := creator.CreateUser(ctx, u); err != nil {
			return err
		}
		return s.Repo.SaveSession(ctx, Hash(plain), u.ID, csrf, time.Now().UTC().Add(24*time.Hour))
	}
	if tx, ok := s.Repo.(registrationTransaction); ok {
		err = tx.Atomic(ctx, create)
	} else {
		err = create(ctx)
	}
	if err != nil {
		return shop.User{}, "", "", err
	}
	return u, plain, csrf, nil
}
