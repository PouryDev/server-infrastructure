package shop

import (
	"errors"
	"time"
)

var ErrTryOnKeyRequired = errors.New("برای اتصال واقعی، ابتدا کلید GapGPT را وارد کنید.")
var ErrTryOnCachePending = errors.New("تنظیمات در پایگاه داده ذخیره شد. همگام‌سازی Redis هنوز کامل نشده است.")

const DefaultTryOnModel = "gpt-image-1-mini"

type TryOnConfig struct {
	Model              string `json:"model"`
	LivePhoto          bool   `json:"livePhoto"`
	KeyConfigured      bool   `json:"-"`
	CredentialRevision int64  `json:"-"`
}

type TryOnCost struct {
	USD  *float64 `json:"costUSD"`
	Kind string   `json:"costKind"`
}

type TryOnAttempt struct {
	ID    int64  `json:"id"`
	Model string `json:"model"`
	TryOnCost
	State     string    `json:"state"`
	CreatedAt time.Time `json:"createdAt"`
	Released  bool      `json:"released"`
	TryOnDiagnostics
}

type TryOnDiagnostics struct {
	RequestID string `json:"requestId,omitempty"`
	Status    int    `json:"providerStatus,omitempty"`
	Code      string `json:"providerCode,omitempty"`
}
