package shop

import (
	"fmt"
	stdhtml "html"
	"net/url"
	"strings"

	"golang.org/x/net/html"
)

// SanitizeEnamad accepts a standard Enamad anchor/image badge and emits a fixed
// safe structure. Merchant supplied scripts, styles and event handlers never run.
func SanitizeEnamad(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", nil
	}
	invalid := func() (string, error) {
		return "", fmt.Errorf("%w: کد اینماد باید فقط شامل لینک و تصویر HTTPS معتبر اینماد باشد؛ اسکریپت و رویداد مجاز نیست", ErrInvalid)
	}
	if len(raw) > 16000 {
		return invalid()
	}
	doc, err := html.Parse(strings.NewReader(raw))
	if err != nil {
		return invalid()
	}
	var href, src, code string
	anchors, images := 0, 0
	var visit func(*html.Node, bool) bool
	visit = func(node *html.Node, inAnchor bool) bool {
		if node.Type == html.TextNode && strings.TrimSpace(node.Data) != "" {
			return false
		}
		if node.Type == html.ElementNode {
			switch node.Data {
			case "html", "head", "body":
			case "a":
				if inAnchor {
					return false
				}
				anchors++
				inAnchor = true
			case "img":
				if !inAnchor {
					return false
				}
				images++
			default:
				return false
			}
			for _, a := range node.Attr {
				if a.Namespace != "" || strings.HasPrefix(strings.ToLower(a.Key), "on") {
					return false
				}
				if node.Data == "a" && a.Key == "href" {
					href = a.Val
				}
				if node.Data == "img" && a.Key == "src" {
					src = a.Val
				}
				if node.Data == "img" && a.Key == "code" {
					if len(a.Val) > 512 {
						return false
					}
					code = a.Val
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			if !visit(child, inAnchor) {
				return false
			}
		}
		return true
	}
	if !visit(doc, false) || anchors != 1 || images != 1 || !enamadURL(href) || !enamadURL(src) {
		return invalid()
	}
	badge := `<a class="enamad-badge" href="` + stdhtml.EscapeString(href) + `" target="_blank" rel="noopener external" referrerpolicy="origin"><img src="` + stdhtml.EscapeString(src) + `" alt="نماد اعتماد الکترونیکی" referrerpolicy="origin" loading="lazy" decoding="async"`
	if code != "" {
		badge += ` code="` + stdhtml.EscapeString(code) + `"`
	}
	return badge + `></a>`, nil
}

func enamadURL(raw string) bool {
	if strings.ContainsAny(raw, "\\\r\n\t") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Host == "" || u.Port() != "" && u.Port() != "443" {
		return false
	}
	switch strings.ToLower(u.Hostname()) {
	case "enamad.ir", "www.enamad.ir", "trustseal.enamad.ir", "logo.enamad.ir":
		return true
	}
	return false
}
