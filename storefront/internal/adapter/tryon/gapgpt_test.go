package tryon

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestGapGPTImageEditRequiresOneMultipartRequest(t *testing.T) {
	var sent atomic.Int32
	var source bytes.Buffer
	if err := jpeg.Encode(&source, image.NewRGBA(image.Rect(0, 0, 320, 240)), nil); err != nil {
		t.Fatal(err)
	}
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent.Add(1)
		if r.Method != "POST" || r.URL.Path != "/v1/images/edits" {
			t.Error("unexpected route")
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		defer r.MultipartForm.RemoveAll()
		references := r.MultipartForm.File["image[]"]
		if len(references) != 2 || references[0].Filename != "selfie.jpg" || references[1].Filename != "lens.jpg" ||
			references[0].Header.Get("Content-Type") != "image/jpeg" || references[1].Header.Get("Content-Type") != "image/jpeg" {
			t.Error("must send two typed, ordered image references")
		}
		if r.FormValue("n") != "1" || r.FormValue("model") != "gpt-image-2" || r.FormValue("quality") != "low" {
			t.Error("wrong generation controls")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Request-Id", "fixture-image")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"b64_json": base64.StdEncoding.EncodeToString(source.Bytes())}}})
	}))
	defer gateway.Close()
	client := New()
	client.editURL = gateway.URL + "/v1/images/edits"
	model, _ := FindModel("gpt-image-2")
	out, err := client.Edit(t.Context(), "fake-credential", model, source.Bytes(), source.Bytes(), "#ffffff")
	if err != nil || sent.Load() != 1 {
		t.Fatalf("requests=%d err=%v", sent.Load(), err)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(out.Image))
	if err != nil || cfg.Width != 480 || cfg.Height != 360 {
		t.Fatalf("expected 480px preview, got %+v: %v", cfg, err)
	}
	if out.Diagnostics.Status != 200 || out.Diagnostics.RequestID != "fixture-image" || out.Cost.Kind != "estimated" {
		t.Fatal("missing response metadata")
	}
}

func TestGapGPT404DoesNotRetryOrGuessCharge(t *testing.T) {
	var sent atomic.Int32
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent.Add(1)
		w.Header().Set("X-Request-Id", "rejected-fixture")
		w.WriteHeader(404)
		_, _ = w.Write([]byte(`{"error":{"code":"model_not_found","message":"payload should never be logged"},"usage":{"input_tokens":0,"output_tokens":0}}`))
	}))
	defer gateway.Close()
	client := New()
	client.editURL = gateway.URL
	model, _ := FindModel("gpt-image-1-mini")
	out, err := client.Edit(t.Context(), "fake-credential", model, []byte("mock-reference"), []byte("mock-reference"), "#ffffff")
	if err == nil || sent.Load() != 1 {
		t.Fatalf("expected exactly one rejected call: requests=%d error=%v", sent.Load(), err)
	}
	if out.Diagnostics.Status != 404 || out.Diagnostics.Code != "model_not_found" || out.Diagnostics.RequestID != "rejected-fixture" || out.Cost.USD != nil || out.Cost.Kind != "unknown" {
		t.Fatal("rejected request was misclassified or priced")
	}
}
