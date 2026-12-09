package web

import (
	"bytes"
	"embed"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/google/uuid"
)

func (s *Server) mediaUpload(w http.ResponseWriter, r *http.Request, u shop.User) {
	select {
	case s.uploadSlots <- struct{}{}:
		defer func() { <-s.uploadSlots }()
	default:
		jsonOut(w, 429, map[string]string{"error": "کمی بعد دوباره تلاش کنید"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
	if e := r.ParseMultipartForm(1 << 20); e != nil {
		failure(w, shop.ErrInvalid)
		return
	}
	defer r.MultipartForm.RemoveAll()
	f, h, e := r.FormFile("file")
	if e != nil {
		failure(w, shop.ErrInvalid)
		return
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 8<<20))
	if e != nil || len(b) == 0 || len(b) >= 8<<20 {
		failure(w, shop.ErrInvalid)
		return
	}
	kind := http.DetectContentType(b)
	if !slices.Contains([]string{"image/jpeg", "image/png", "image/webp"}, kind) {
		failure(w, fmt.Errorf("%w: تصویر PNG، JPEG یا WebP انتخاب کنید", shop.ErrInvalid))
		return
	}
	id := uuid.NewString()
	path := filepath.Join(s.Uploads, "media-"+id)
	if e = os.WriteFile(path, b, 0644); e != nil {
		failure(w, fmt.Errorf("ذخیره تصویر انجام نشد"))
		return
	}
	a := shop.Upload{ID: id, UserID: u.ID, Name: filepath.Base(h.Filename), MIME: kind, Size: int64(len(b)), CreatedAt: time.Now()}
	if e = s.App.SaveMedia(r.Context(), u, a); e != nil {
		_ = os.Remove(path)
		failure(w, e)
		return
	}
	jsonOut(w, 201, map[string]string{"url": "/media/" + id})
}
func (s *Server) media(w http.ResponseWriter, r *http.Request) {
	a, e := s.App.Media(r.Context(), r.PathValue("id"))
	if e != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", a.MIME)
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeFile(w, r, filepath.Join(s.Uploads, "media-"+a.ID))
}
func (s *Server) download(w http.ResponseWriter, r *http.Request, u shop.User) {
	a, e := s.App.File(r.Context(), u, r.PathValue("id"))
	if e != nil {
		failure(w, e)
		return
	}
	if a.UserID != u.ID && !u.CanManage() {
		failure(w, shop.ErrForbidden)
		return
	}
	w.Header().Set("Content-Type", a.MIME)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": a.Name}))
	http.ServeFile(w, r, filepath.Join(s.Uploads, a.ID))
}

func (s *Server) upload(w http.ResponseWriter, r *http.Request, u shop.User) {
	select {
	case s.uploadSlots <- struct{}{}:
		defer func() { <-s.uploadSlots }()
	default:
		jsonOut(w, 429, map[string]string{"error": "بارگذاری‌ها در حال پردازش‌اند؛ کمی بعد تلاش کنید"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 20<<20)
	if e := r.ParseMultipartForm(1 << 20); e != nil {
		failure(w, shop.ErrInvalid)
		return
	}
	defer r.MultipartForm.RemoveAll()
	p, e := s.App.Product(r.Context(), r.FormValue("productId"))
	if e != nil {
		failure(w, e)
		return
	}
	settings, e := s.App.Settings(r.Context())
	if e != nil || !settings.Modules["attachments"] {
		failure(w, shop.ErrForbidden)
		return
	}
	if _, e = p.Variant(r.FormValue("variantId")); e != nil {
		failure(w, e)
		return
	}
	var rule shop.AttachmentRule
	for _, a := range p.Attachments {
		if a.ID == r.FormValue("ruleId") {
			rule = a
		}
	}
	if rule.ID == "" {
		failure(w, shop.ErrInvalid)
		return
	}
	f, h, e := r.FormFile("file")
	if e != nil {
		failure(w, shop.ErrInvalid)
		return
	}
	defer f.Close()
	if h.Size > rule.MaxBytes {
		failure(w, fmt.Errorf("%w: حجم فایل بیش از حد مجاز است", shop.ErrInvalid))
		return
	}
	raw, e := io.ReadAll(io.LimitReader(f, rule.MaxBytes+1))
	if e != nil || int64(len(raw)) > rule.MaxBytes {
		failure(w, shop.ErrInvalid)
		return
	}
	mime := http.DetectContentType(raw)
	if !slices.Contains(rule.Types, mime) {
		failure(w, fmt.Errorf("%w: فرمت فایل مجاز نیست", shop.ErrInvalid))
		return
	}
	id := uuid.NewString()
	path := filepath.Join(s.Uploads, id)
	if e = os.WriteFile(path, raw, 0600); e != nil {
		failure(w, fmt.Errorf("ذخیره فایل ممکن نشد؛ دوباره تلاش کنید"))
		return
	}
	a := shop.Upload{ID: id, UserID: u.ID, ProductID: p.ID, VariantID: r.FormValue("variantId"), RuleID: rule.ID, Name: filepath.Base(h.Filename), MIME: mime, Size: int64(len(raw)), CreatedAt: time.Now()}
	if e = s.App.SaveUpload(r.Context(), u, a); e != nil {
		_ = os.Remove(path)
		failure(w, e)
		return
	}
	jsonOut(w, 201, a)
}

//go:embed productmedia/*.jpg
var productImages embed.FS

// Keep the URLs already persisted in the catalog and returned by commerce APIs.
func productImage(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	image, err := productImages.ReadFile("productmedia/" + name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(image))
}
