package vpn

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCONNECTKeepsDestinationAndBufferedBytes(t *testing.T) {
	seen := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect || r.Header.Get("Proxy-Authorization") != "Basic dXNlcjpwYXNz" {
			w.WriteHeader(http.StatusProxyAuthRequired)
			return
		}
		seen <- r.Host
		conn, buffer, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = buffer.WriteString("HTTP/1.1 200 Connection Established\r\n\r\nhello")
		_ = buffer.Flush()
	}))
	defer server.Close()
	dial, err := Dialer(strings.Replace(server.URL, "://", "://user:pass@", 1), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := dial(context.Background(), "tcp", "provider.example:443")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	data, err := io.ReadAll(conn)
	if err != nil || string(data) != "hello" || <-seen != "provider.example:443" {
		t.Fatalf("CONNECT lost target or tunnel bytes: %q, %v", data, err)
	}
}

func TestRefusedVPNNeverFallsBackToDestination(t *testing.T) {
	var requests atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer target.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) }))
	defer server.Close()
	dial, err := Dialer(server.URL, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: Transport(nil, dial), Timeout: time.Second}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, target.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp, err := client.Do(req); err == nil {
		resp.Body.Close()
		t.Fatal("refused VPN request succeeded")
	}
	if requests.Load() != 0 {
		t.Fatal("VPN failure leaked a direct request")
	}
}

func TestCONNECTHandshakeHonorsCancellation(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		close(entered)
		<-release
	}))
	defer server.Close()
	defer close(release)
	dial, err := Dialer(server.URL, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	finished := make(chan error, 1)
	go func() {
		conn, err := dial(ctx, "tcp", "provider.example:443")
		if conn != nil {
			conn.Close()
		}
		finished <- err
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("proxy handshake did not start")
	}
	cancel()
	select {
	case err := <-finished:
		if err == nil {
			t.Fatal("cancelled handshake succeeded")
		}
	case <-time.After(time.Second):
		t.Fatal("cancellation did not interrupt CONNECT")
	}
}

func TestExplicitDirectTransportIgnoresProcessProxy(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://unreachable.invalid:1")
	t.Setenv("HTTPS_PROXY", "http://unreachable.invalid:1")
	t.Setenv("ALL_PROXY", "socks5://unreachable.invalid:1")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer server.Close()
	tr := Transport(nil, nil)
	defer tr.CloseIdleConnections()
	if tr.Proxy != nil {
		t.Fatal("direct transport retained an implicit proxy")
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := (&http.Client{Transport: tr, Timeout: time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
}

func TestInvalidURLsDoNotExposeCredentials(t *testing.T) {
	for _, raw := range []string{"ftp://user:secret@host:21", "http://host/path", "http://host?token=secret", "://", "http://"} {
		_, err := Dialer(raw, time.Second)
		if err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatalf("invalid URL accepted or credential exposed: %v", err)
		}
	}
}
