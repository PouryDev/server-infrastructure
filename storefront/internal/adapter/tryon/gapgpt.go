// Package tryon adapts the server's photo try-on flow to GapGPT's image edit API.
package tryon

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

const endpoint = "https://api.gapgpt.app/v1/images/edits"

type Model struct {
	ID                        string  `json:"id"`
	Size                      string  `json:"size"`
	Estimate                  float64 `json:"estimateUSD"`
	TextIn, ImageIn, ImageOut float64 `json:"-"`
}

// These GapGPT-listed models use the OpenAI Images Edits request. Start with
// mini because the lower-priced text-to-image listing isn't evidence of edit support.
// Estimates are planning figures, not provider charges.
var Models = []Model{
	{shop.DefaultTryOnModel, "1024x1024", 0.006, 2, 2.5, 4},
	{"gpt-image-2", "1024x1024", 0.020, 5, 8, 30},
	{"gpt-image-2.6-flare", "832x832", 0.016, 0, 8, 30},
	{"gpt-image-2.6-sunburst", "832x832", 0.016, 0, 8, 30},
}

func FindModel(id string) (Model, bool) {
	for _, m := range Models {
		if m.ID == id {
			return m, true
		}
	}
	return Model{}, false
}

type Result struct {
	Image       []byte
	Cost        shop.TryOnCost
	Diagnostics shop.TryOnDiagnostics
}

type Client struct {
	httpClient *http.Client
	editURL    string
}

func New() *Client {
	return &Client{
		editURL:    endpoint,
		httpClient: &http.Client{Timeout: 50 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}
}

const maxOutput = 24 << 20

func (c *Client) Edit(ctx context.Context, key string, model Model, selfie, product []byte, shade string) (Result, error) {
	out := Result{Cost: shop.TryOnCost{Kind: "unknown"}}
	if key == "" {
		return out, errors.New("GapGPT is not configured")
	}
	var payload bytes.Buffer
	m := multipart.NewWriter(&payload)
	fields := [][2]string{
		{"model", model.ID}, {"quality", "low"}, {"size", model.Size}, {"n", "1"}, {"output_format", "jpeg"},
		{"prompt", fmt.Sprintf("Edit image 1, the customer selfie. Change ONLY the two irises to simulate the cosmetic lens in image 2; image 2 is a product color reference, not a person. Match its subtle texture and shade (%s). Preserve pupil, whites, specular highlights, eyelashes, face, expression, hair, lighting and original camera view. Use a natural transparent blend. Do not zoom in, add makeup, text, borders, extra eyes or turn this into a new portrait. Return one edited photograph.", shade)},
	}
	for _, field := range fields {
		if err := m.WriteField(field[0], field[1]); err != nil {
			return out, err
		}
	}
	for _, ref := range []struct {
		name string
		data []byte
	}{{"selfie.jpg", selfie}, {"lens.jpg", product}} {
		header := make(textproto.MIMEHeader)
		header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="image[]"; filename="%s"`, ref.name))
		header.Set("Content-Type", "image/jpeg")
		part, err := m.CreatePart(header)
		if err != nil {
			return out, err
		}
		if _, err := part.Write(ref.data); err != nil {
			return out, err
		}
	}
	if err := m.Close(); err != nil {
		return out, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.editURL, &payload)
	if err != nil {
		return out, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", m.FormDataContentType())
	// One billable POST, no retries, fallback, model discovery or redirect replay.
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return out, fmt.Errorf("GapGPT edit transport: %w", err)
	}
	defer resp.Body.Close()
	out.Diagnostics.Status = resp.StatusCode
	out.Diagnostics.RequestID = safeReference(resp.Header.Get("X-Request-Id"))
	if resp.StatusCode != http.StatusOK {
		var rejected struct {
			Error struct {
				Code    string
				Type    string
				Message string
			}
			Cost *float64 `json:"cost_usd"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<10)).Decode(&rejected); err == nil {
			out.Diagnostics.Code = classifyRejection(rejected.Error.Code, rejected.Error.Message)
			if validCost(rejected.Cost) {
				out.Cost = shop.TryOnCost{USD: rejected.Cost, Kind: "reported"}
			}
		}
		return out, fmt.Errorf("GapGPT image edit status %d", resp.StatusCode)
	}
	var data struct {
		Data []struct {
			B64 string `json:"b64_json"`
			URL string `json:"url"`
		}
		Cost  *float64 `json:"cost_usd"`
		Usage struct {
			Cost    *float64 `json:"cost_usd"`
			Output  int      `json:"output_tokens"`
			Details struct {
				Text  int `json:"text_tokens"`
				Image int `json:"image_tokens"`
			} `json:"input_tokens_details"`
		}
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxOutput)).Decode(&data); err != nil {
		return out, errors.New("unreadable GapGPT response")
	}
	switch {
	case validCost(data.Cost):
		out.Cost = shop.TryOnCost{USD: data.Cost, Kind: "reported"}
	case validCost(data.Usage.Cost):
		out.Cost = shop.TryOnCost{USD: data.Usage.Cost, Kind: "reported"}
	case data.Usage.Output > 0 && data.Usage.Details.Image > 0 && model.TextIn > 0:
		amount := (float64(data.Usage.Output)*model.ImageOut + float64(data.Usage.Details.Image)*model.ImageIn + float64(data.Usage.Details.Text)*model.TextIn) / 1e6
		out.Cost = shop.TryOnCost{USD: &amount, Kind: "estimated"}
	}
	if len(data.Data) != 1 {
		out.Diagnostics.Code = "missing_image"
		return out, errors.New("GapGPT response does not contain one image")
	}
	var raw []byte
	if first := data.Data[0]; first.B64 != "" {
		raw, err = base64.StdEncoding.DecodeString(first.B64)
	} else if first.URL != "" {
		raw, err = c.downloadOutput(ctx, first.URL)
	}
	if err != nil {
		return out, errors.New("cannot read generated image")
	}
	out.Image, err = JPEG(raw, 480, 82, true)
	if err != nil {
		out.Diagnostics.Code = "invalid_image"
	}
	if err == nil && out.Cost.Kind == "unknown" {
		out.Cost = shop.TryOnCost{USD: &model.Estimate, Kind: "estimated"}
	}
	return out, err
}

var referencePattern = regexp.MustCompile(`^[a-zA-Z0-9._:-]{1,120}$`)

func safeReference(raw string) string {
	if referencePattern.MatchString(raw) {
		return raw
	}
	return ""
}

// Store only short classifications, never the upstream body: a vendor may
// include the prompt, file information, or other sensitive values in a message.
func classifyRejection(code, message string) string {
	code = strings.ToLower(code)
	m := strings.ToLower(message)
	switch {
	case code == "model_not_found" || strings.Contains(m, "model_not_found") ||
		strings.Contains(m, "model") && (strings.Contains(m, "does not exist") || strings.Contains(m, "not found") || strings.Contains(m, "not available") || strings.Contains(m, "not supported")):
		return "model_not_found"
	case strings.Contains(m, "no available channel") || code == "no_available_channel":
		return "no_available_channel"
	case strings.Contains(m, "invalid url") || code == "route_not_found":
		return "route_not_found"
	case code == "insufficient_quota" || strings.Contains(m, "insufficient quota"):
		return "insufficient_quota"
	case code == "invalid_api_key" || strings.Contains(m, "invalid token"):
		return "invalid_api_key"
	default:
		return ""
	}
}

func validCost(x *float64) bool {
	return x != nil && !math.IsNaN(*x) && !math.IsInf(*x, 0) && *x >= 0 && *x < 1000
}

func outputURL(raw string) (*url.URL, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return nil, false
	}
	h := strings.ToLower(u.Hostname())
	for _, root := range []string{"gapgpt.app", "gapapi.com", "oaiusercontent.com", "blob.core.windows.net"} {
		if h == root || strings.HasSuffix(h, "."+root) {
			return u, true
		}
	}
	return nil, false
}

func (c *Client) downloadOutput(ctx context.Context, raw string) ([]byte, error) {
	u, ok := outputURL(raw)
	if !ok {
		return nil, errors.New("unrecognized image host")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	// The separate GET has no generation cost and never carries an API key.
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, errors.New("output download unavailable")
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxOutput+1))
	if len(b) > maxOutput {
		return nil, errors.New("output exceeds image limit")
	}
	return b, err
}

// JPEG bounds allocation, removes metadata, and resizes while retaining aspect ratio.
func JPEG(raw []byte, edge, quality int, exact bool) ([]byte, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || min(cfg.Width, cfg.Height) < 64 || max(cfg.Width, cfg.Height) > 6000 || int64(cfg.Width)*int64(cfg.Height) > 10_000_000 {
		return nil, errors.New("expected a bounded JPEG or PNG photograph")
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, errors.New("invalid image encoding")
	}
	w, h := cfg.Width, cfg.Height
	bound := max(w, h)
	if exact || bound > edge {
		w = max(1, (w*edge+bound/2)/bound)
		h = max(1, (h*edge+bound/2)/bound)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	b := src.Bounds()
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			// Average up to four taps for lower aliasing at preview sizes.
			x1, x2 := (4*x+1)*cfg.Width/(4*w), (4*x+3)*cfg.Width/(4*w)
			y1, y2 := (4*y+1)*cfg.Height/(4*h), (4*y+3)*cfg.Height/(4*h)
			r, g, bl := uint32(0), uint32(0), uint32(0)
			for _, p := range [4]image.Point{{X: x1, Y: y1}, {X: x1, Y: y2}, {X: x2, Y: y1}, {X: x2, Y: y2}} {
				pr, pg, pb, a := src.At(b.Min.X+p.X, b.Min.Y+p.Y).RGBA()
				// Composite partially transparent product art on white.
				r += pr + (0xffff - a)
				g += pg + (0xffff - a)
				bl += pb + (0xffff - a)
			}
			dst.SetRGBA(x, y, color.RGBA{R: uint8(r >> 10), G: uint8(g >> 10), B: uint8(bl >> 10), A: 255})
		}
	}
	var out bytes.Buffer
	if err = jpeg.Encode(&out, dst, &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
