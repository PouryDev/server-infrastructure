package catalogcache

import (
	"bytes"
	"compress/gzip"
	"errors"
	"testing"
)

func TestBoundedEnvelopeCompressionAndDecode(t *testing.T) {
	for _, raw := range [][]byte{[]byte("small"), bytes.Repeat([]byte("catalog-card-json"), 10000)} {
		encoded, err := encode(raw)
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := decode(encoded)
		if err != nil || !bytes.Equal(decoded, raw) {
			t.Fatalf("roundtrip: %v", err)
		}
		if len(raw) > maxPayload && len(encoded) > maxPayload {
			t.Fatal("repetitive public cards did not compress")
		}
	}
	if _, err := encode(make([]byte, maxDocument+1)); !errors.Is(err, ErrPayloadSize) {
		t.Fatal("unbounded encode")
	}
	var out bytes.Buffer
	out.Write(gzipHeader)
	writer := gzip.NewWriter(&out)
	if _, err := writer.Write(make([]byte, maxDocument+1)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := decode(out.Bytes()); !errors.Is(err, ErrPayloadSize) {
		t.Fatalf("decompression exceeded document limit: %v", err)
	}
}
