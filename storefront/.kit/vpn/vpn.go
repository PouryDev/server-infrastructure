// Package vpn connects outbound clients to the shared infrastructure's Xray proxy.
// It never reads process-wide proxy variables or falls back to a direct connection.
package vpn

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/proxy"
)

// DefaultURL is reachable by services on the shared Docker network infra.
// Applications may override it through their deployment environment.
const DefaultURL = "http://xray:10809"

type DialFunc func(context.Context, string, string) (net.Conn, error)

// Dialer builds an HTTP CONNECT or SOCKS5 dialer. An empty URL explicitly selects
// direct connections. Creating a dialer does not contact the proxy.
func Dialer(raw string, timeout time.Duration) (DialFunc, error) {
	direct := &net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}
	if raw == "" {
		return direct.DialContext, nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, errors.New("vpn: invalid proxy URL")
	}
	port := u.Port()
	switch u.Scheme {
	case "socks5", "socks5h":
		if port == "" {
			port = "1080"
		}
		var auth *proxy.Auth
		if u.User != nil {
			password, _ := u.User.Password()
			auth = &proxy.Auth{User: u.User.Username(), Password: password}
		}
		d, err := proxy.SOCKS5("tcp", net.JoinHostPort(u.Hostname(), port), auth, direct)
		if err != nil {
			return nil, errors.New("vpn: invalid SOCKS5 configuration")
		}
		return d.(proxy.ContextDialer).DialContext, nil
	case "http", "https":
		if port == "" {
			port = "80"
			if u.Scheme == "https" {
				port = "443"
			}
		}
	default:
		return nil, errors.New("vpn: expected an HTTP CONNECT or SOCKS5 proxy")
	}
	address := net.JoinHostPort(u.Hostname(), port)
	auth := ""
	if u.User != nil {
		password, _ := u.User.Password()
		auth = "Basic " + base64.StdEncoding.EncodeToString([]byte(u.User.Username()+":"+password))
	}
	return func(ctx context.Context, network, target string) (net.Conn, error) {
		if network != "tcp" && network != "tcp4" && network != "tcp6" {
			return nil, errors.New("vpn: CONNECT requires TCP")
		}
		if _, _, err := net.SplitHostPort(target); err != nil || strings.ContainsAny(target, "\r\n\t ") {
			return nil, errors.New("vpn: invalid tunnel destination")
		}
		conn, err := direct.DialContext(ctx, "tcp", address)
		if err != nil {
			return nil, err
		}
		ok := false
		defer func() {
			if !ok {
				_ = conn.Close()
			}
		}()
		deadline := time.Now().Add(timeout)
		if timeout <= 0 {
			deadline = time.Now().Add(15 * time.Second)
		}
		if until, exists := ctx.Deadline(); exists && until.Before(deadline) {
			deadline = until
		}
		_ = conn.SetDeadline(deadline)
		cancelled := make(chan struct{})
		rawConn := conn
		stop := context.AfterFunc(ctx, func() { _ = rawConn.Close(); close(cancelled) })
		defer func() {
			if !stop() {
				<-cancelled
			}
		}()
		if u.Scheme == "https" {
			secured := tls.Client(conn, &tls.Config{ServerName: u.Hostname(), MinVersion: tls.VersionTLS12})
			if err := secured.HandshakeContext(ctx); err != nil {
				return nil, err
			}
			conn = secured
		}
		req := &http.Request{Method: http.MethodConnect, URL: &url.URL{Opaque: target}, Host: target, Header: http.Header{}}
		if auth != "" {
			req.Header.Set("Proxy-Authorization", auth)
		}
		if err := req.Write(conn); err != nil {
			return nil, err
		}
		reader := bufio.NewReader(conn)
		resp, err := http.ReadResponse(reader, req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			return nil, fmt.Errorf("vpn: proxy refused CONNECT (%d)", resp.StatusCode)
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		_ = conn.SetDeadline(time.Time{})
		ok = true
		return &bufferedConn{Conn: conn, reader: reader}, nil
	}, nil
}

// Transport clones a transport and uses an explicit dialer for every connection.
// Proxy variables are intentionally ignored, including on the direct path.
func Transport(base *http.Transport, dial DialFunc) *http.Transport {
	if base == nil {
		base = http.DefaultTransport.(*http.Transport)
	}
	tr := base.Clone()
	tr.Proxy = nil
	tr.DialTLSContext = nil
	tr.DialTLS = nil //nolint:staticcheck // Clear the legacy hook too, so it cannot bypass the selected route.
	if dial == nil {
		dial = (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	}
	tr.DialContext = dial
	return tr
}

type bufferedConn struct {
	net.Conn
	reader *bufio.Reader
}

func (c *bufferedConn) Read(p []byte) (int, error) { return c.reader.Read(p) }
