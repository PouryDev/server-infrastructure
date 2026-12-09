package commerce

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

type NotificationTestSender interface {
	SendTest(context.Context, shop.OrderNotificationSettings, string) error
}

type NotificationTestResult struct {
	Sent      bool   `json:"sent"`
	Provider  string `json:"provider"`
	ErrorCode string `json:"errorCode,omitempty"`
}

// TestOrderNotification uses only saved, decrypted routing. It never creates an
// order or enters the payment notification queue, and never retries a test send.
func (s *Service) TestOrderNotification(ctx context.Context, u shop.User) (NotificationTestResult, error) {
	var result NotificationTestResult
	if u.Role != "admin" {
		return result, shop.ErrForbidden
	}
	settings, err := s.repo.Settings(ctx, false)
	if err != nil {
		return result, err
	}
	config := settings.OrderNotifications.Normalized()
	// A connection may be tested before automatic order notifications are enabled.
	config.Enabled = true
	if config.ValidateReady() != nil || s.NotificationTester == nil {
		return result, fmt.Errorf("%w: ابتدا پیام‌رسان، توکن بات و شناسه گروه را ذخیره کنید", shop.ErrInvalid)
	}
	limiter, ok := s.repo.(interface {
		Allow(context.Context, string, int, time.Duration) (bool, error)
	})
	if !ok {
		return result, fmt.Errorf("%w: ارسال پیام تست در دسترس نیست", shop.ErrInvalid)
	}
	allowed, err := limiter.Allow(ctx, "order-notification-test", 3, time.Minute)
	if err != nil {
		return result, err
	}
	result.Provider = config.Provider
	if !allowed {
		result.ErrorCode = "rate_limited"
		return result, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	err = s.NotificationTester.SendTest(ctx, config, settings.Name)
	if err != nil {
		var classified interface{ Code() string }
		result.ErrorCode = "unknown"
		if errors.As(err, &classified) {
			result.ErrorCode = shop.NotificationErrorCode(classified.Code())
		}
	} else {
		result.Sent = true
	}
	code := result.ErrorCode
	if result.Sent {
		code = "sent"
	}
	_ = s.repo.Audit(ctx, u.ID, "order_notification.test."+code, config.Provider)
	return result, nil
}

func (s *Service) OrderNotificationStatus(ctx context.Context, u shop.User) (shop.OrderNotificationStatus, error) {
	if u.Role != "admin" {
		return shop.OrderNotificationStatus{}, shop.ErrForbidden
	}
	if status, ok := s.repo.(interface {
		OrderNotificationStatus(context.Context) (shop.OrderNotificationStatus, error)
	}); ok {
		return status.OrderNotificationStatus(ctx)
	}
	return shop.OrderNotificationStatus{}, nil
}
