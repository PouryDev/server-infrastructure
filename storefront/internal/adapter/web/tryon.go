package web

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/PouryDev/storefront/internal/adapter/tryon"
	"github.com/PouryDev/storefront/internal/domain/shop"
)

type tryOnRepository interface {
	TryOnConfig(context.Context) (shop.TryOnConfig, error)
	SaveTryOnConfig(context.Context, shop.TryOnConfig, *string) error
	TryOnCredential(context.Context, int64) (string, error)
	TryOnAttempt(context.Context) (*shop.TryOnAttempt, error)
	ClaimTryOn(context.Context, string, int64) (bool, error)
	FinishTryOn(context.Context, string, shop.TryOnDiagnostics, shop.TryOnCost) error
	ReleaseFailedTryOn(context.Context, int64) (bool, error)
}
type tryOnEditor interface {
	Edit(context.Context, string, tryon.Model, []byte, []byte, string) (tryon.Result, error)
}

type TryOn struct {
	Repo   tryOnRepository
	Editor tryOnEditor
}

func (s *Server) tryOnRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/try-it-on/photo", s.tryOnPhotoMode)
	m.HandleFunc("POST /api/try-it-on/photo/{slug}/{variant}", s.tryOnPhoto)
	m.HandleFunc("GET /api/admin/try-it-on", s.protected(s.tryOnAdmin, true))
	m.HandleFunc("PUT /api/admin/try-it-on", s.protected(s.tryOnAdmin, true))
	m.HandleFunc("POST /api/admin/try-it-on/release-failed", s.protected(s.tryOnRelease, true))
}

func (s *Server) tryOnEnabled(r *http.Request) bool {
	if s.TryOn == nil || s.App == nil {
		return false
	}
	settings, err := s.App.Settings(r.Context())
	return err == nil && settings.Modules["try-it-on"]
}
func (s *Server) tryOnPhotoMode(w http.ResponseWriter, r *http.Request) {
	if !s.tryOnEnabled(r) {
		failure(w, shop.ErrNotFound)
		return
	}
	c, e := s.TryOn.Repo.TryOnConfig(r.Context())
	if e != nil {
		failure(w, e)
		return
	}
	a, e := s.TryOn.Repo.TryOnAttempt(r.Context())
	if e != nil {
		failure(w, e)
		return
	}
	mode := "mock"
	if a != nil && !a.Released {
		mode = "limit"
	} else if c.LivePhoto && c.KeyConfigured && s.TryOn.Editor != nil {
		mode = "gapgpt"
	}
	jsonOut(w, 200, map[string]string{"mode": mode})
}

func (s *Server) tryOnAdmin(w http.ResponseWriter, r *http.Request, u shop.User) {
	if u.Role != "admin" {
		failure(w, shop.ErrForbidden)
		return
	}
	if s.TryOn == nil {
		failure(w, shop.ErrNotFound)
		return
	}
	repo := s.TryOn.Repo
	pending := false
	if r.Method == http.MethodPut {
		var in struct {
			shop.TryOnConfig
			APIKey   string `json:"apiKey"`
			ClearKey bool   `json:"clearKey"`
		}
		if err := decode(w, r, &in); err != nil {
			failure(w, err)
			return
		}
		if _, ok := tryon.FindModel(in.Model); !ok {
			failure(w, shop.ErrInvalid)
			return
		}
		var replacement *string
		key := strings.TrimSpace(in.APIKey)
		switch {
		case in.ClearKey && key != "", key != "" && !tryOnKey.MatchString(key):
			jsonOut(w, 400, map[string]string{"error": "کلید نامعتبر است یا حذف و جایگزینی هم‌زمان انتخاب شده است."})
			return
		case in.ClearKey || key != "":
			replacement = &key
		}
		if err := repo.SaveTryOnConfig(r.Context(), in.TryOnConfig, replacement); err != nil {
			switch {
			case errors.Is(err, shop.ErrTryOnKeyRequired):
				jsonOut(w, 409, map[string]string{"error": err.Error()})
				return
			case errors.Is(err, shop.ErrTryOnCachePending):
				pending = true
				slog.Warn("try-on credential committed; Redis mirror pending")
			default:
				failure(w, err)
				return
			}
		}
	}
	c, err := repo.TryOnConfig(r.Context())
	if err != nil {
		failure(w, err)
		return
	}
	a, err := repo.TryOnAttempt(r.Context())
	if err != nil {
		failure(w, err)
		return
	}
	status := http.StatusOK
	if pending {
		status = http.StatusAccepted
	}
	jsonOut(w, status, map[string]any{"settings": c, "models": tryon.Models, "attempt": a, "configured": c.KeyConfigured, "cachePending": pending, "enabled": s.tryOnEnabled(r), "previewEdge": 480})
}

func (s *Server) tryOnRelease(w http.ResponseWriter, r *http.Request, u shop.User) {
	if u.Role != "admin" {
		failure(w, shop.ErrForbidden)
		return
	}
	if s.TryOn == nil {
		failure(w, shop.ErrNotFound)
		return
	}
	var in struct {
		ID int64 `json:"id"`
	}
	if err := decode(w, r, &in); err != nil || in.ID <= 0 {
		failure(w, shop.ErrInvalid)
		return
	}
	released, err := s.TryOn.Repo.ReleaseFailedTryOn(r.Context(), in.ID)
	if err != nil {
		failure(w, err)
		return
	}
	if !released {
		jsonOut(w, 409, map[string]string{"error": "این درخواست ناموفق در وضعیت قابل بازکردن نیست."})
		return
	}
	jsonOut(w, 200, map[string]bool{"released": true})
}

const tryOnUploadCap = 600 << 10

var tryOnKey = regexp.MustCompile(`^[!-~]{8,512}$`)
var tryOnColor = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
var tryOnMediaID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,120}$`)

func (s *Server) tryOnPhoto(w http.ResponseWriter, r *http.Request) {
	if !s.tryOnEnabled(r) {
		failure(w, shop.ErrNotFound)
		return
	}
	t := s.TryOn
	c, err := t.Repo.TryOnConfig(r.Context())
	if err != nil {
		failure(w, err)
		return
	}
	if !c.LivePhoto || !c.KeyConfigured || t.Editor == nil {
		jsonOut(w, 409, map[string]string{"error": "موتور GapGPT هنوز برای این فروشگاه فعال نیست. از پیش‌نمایش آزمایشی استفاده کنید."})
		return
	}

	if r.Header.Get("Content-Type") != "image/jpeg" || r.Header.Get("X-Try-On-Consent") != "yes" {
		jsonOut(w, 400, map[string]string{"error": "برای ارسال عکس به GapGPT باید اجازه بدهید و یک تصویر JPEG معتبر انتخاب کنید."})
		return
	}
	p, err := s.App.ProductBySlug(r.Context(), r.PathValue("slug"))
	if err != nil || !p.Active || p.Category != "لنز رنگی" {
		failure(w, shop.ErrNotFound)
		return
	}
	var v shop.Variant
	for _, option := range p.Variants {
		if option.ID == r.PathValue("variant") {
			v = option
			break
		}
	}
	if v.ID == "" || !tryOnColor.MatchString(v.Color) {
		failure(w, shop.ErrNotFound)
		return
	}
	// Bound simultaneous decodes, then validate both images before using the single slot.
	select {
	case s.uploadSlots <- struct{}{}:
		defer func() { <-s.uploadSlots }()
	default:
		jsonOut(w, 429, map[string]string{"error": "در حال پردازش تصویر دیگری هستیم. کمی بعد دوباره تلاش کنید."})
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, tryOnUploadCap))
	if err != nil {
		jsonOut(w, 413, map[string]string{"error": "حجم عکس بیش از حد مجاز است."})
		return
	}
	input, err := tryon.JPEG(raw, 768, 79, false)
	if err != nil {
		jsonOut(w, 400, map[string]string{"error": "عکس قابل استفاده نیست. یک تصویر واضح از روبه‌رو انتخاب کنید."})
		return
	}

	ref, err := s.tryOnReference(r, p, v)
	if err != nil {
		jsonOut(w, 400, map[string]string{"error": "برای این رنگ هنوز تصویر مرجع لنز ثبت نشده است."})
		return
	}
	c, err = t.Repo.TryOnConfig(r.Context())
	if err != nil {
		failure(w, err)
		return
	}
	if !c.LivePhoto || !c.KeyConfigured {
		jsonOut(w, 409, map[string]string{"error": "اتصال GapGPT در حال حاضر خاموش است."})
		return
	}
	model, ok := tryon.FindModel(c.Model)
	if !ok {
		failure(w, shop.ErrInvalid)
		return
	}
	key, err := t.Repo.TryOnCredential(r.Context(), c.CredentialRevision)
	if err != nil {
		failure(w, err)
		return
	}
	allowed, err := t.Repo.ClaimTryOn(r.Context(), model.ID, c.CredentialRevision)
	if err != nil {
		if errors.Is(err, shop.ErrConflict) {
			jsonOut(w, 412, map[string]string{"error": "تنظیمات GapGPT تغییر کرده. صفحه را تازه‌سازی و دوباره تلاش کنید."})
			return
		}
		failure(w, err)
		return
	}
	if !allowed {
		jsonOut(w, 409, map[string]string{"error": "سهمیهٔ تک‌درخواست GapGPT قبلاً مصرف شده است."})
		return
	}
	// Once claimed, even an ambiguous network timeout can be billable. Don't
	// replay. Finish bookkeeping if the browser closed after submission.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 52*time.Second)
	defer cancel()
	out, editErr := t.Editor.Edit(ctx, key, model, input, ref, v.Color)
	state := "completed"
	if editErr != nil {
		state = "failed"
		slog.Warn("try-on provider did not return a usable image", "error", editErr, "provider_status", out.Diagnostics.Status, "provider_code", out.Diagnostics.Code, "provider_request_id", out.Diagnostics.RequestID)
	}
	persist, done := context.WithTimeout(context.WithoutCancel(r.Context()), 4*time.Second)
	defer done()
	if err = t.Repo.FinishTryOn(persist, state, out.Diagnostics, out.Cost); err != nil {
		slog.Error("failed to record try-on ledger entry", "error", err)
	}
	if editErr != nil {
		message := "GapGPT تصویر قابل نمایش برنگرداند. این درخواست خودکار تکرار نمی‌شود."
		switch {
		case out.Diagnostics.Status == 404:
			message = "GapGPT درخواست ویرایش را با خطای ۴۰۴ رد کرد و تصویری برنگرداند. درخواست خودکار تکرار نمی‌شود."
		case out.Diagnostics.Status == 401 || out.Diagnostics.Status == 403:
			message = "GapGPT کلید یا دسترسی این مدل را نپذیرفت. درخواست خودکار تکرار نمی‌شود."
		case out.Diagnostics.Status == 429:
			message = "GapGPT درخواست را به‌دلیل محدودیت مصرف یا نرخ نپذیرفت. درخواست خودکار تکرار نمی‌شود."
		}
		jsonOut(w, 502, map[string]string{"error": message})
		return
	}
	jsonOut(w, 200, map[string]any{"image": "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(out.Image), "source": "gapgpt", "previewEdge": 480})
}

func (s *Server) tryOnReference(r *http.Request, p shop.Product, v shop.Variant) ([]byte, error) {
	src := v.Image
	if src == "" {
		src = p.Image
	}
	var raw []byte
	var err error
	// Prefer the fixture's isolated iris artwork over its product card.
	if key := strings.TrimPrefix(p.Slug, "lenz-"); key != p.Slug && tryOnMediaID.MatchString(key) && src == "/assets/images/lenz/"+key+".jpg" {
		raw, err = storefrontFiles.ReadFile("assets/images/lenz/" + key + "-texture.png")
	} else if id := strings.TrimPrefix(src, "/media/"); id != src && tryOnMediaID.MatchString(id) {
		if _, err = s.App.Media(r.Context(), id); err != nil {
			return nil, err
		}
		var f *os.File
		f, err = os.Open(filepath.Join(s.Uploads, "media-"+id))
		if err != nil {
			return nil, err
		}
		defer f.Close()
		raw, err = io.ReadAll(io.LimitReader(f, 8<<20))
	} else if strings.HasPrefix(src, "/assets/images/") {
		raw, err = storefrontFiles.ReadFile(strings.TrimPrefix(src, "/"))
	} else {
		return nil, errors.New("no local lens reference")
	}
	if err != nil {
		return nil, err
	}
	return tryon.JPEG(raw, 384, 81, false)
}
