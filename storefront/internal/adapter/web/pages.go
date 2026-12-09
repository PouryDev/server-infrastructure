package web

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

//go:embed templates/page.html assets
var storefrontFiles embed.FS
var storefrontPage = template.Must(template.ParseFS(storefrontFiles, "templates/page.html"))

// Keep dependency and cascade order identical to the individual development
// assets. Two requests replace 27 blocking/runtime asset requests on cold loads.
var storefrontStyles = []string{"storefront.css", "controls.css", "persian-date.css", "auth.css", "navigation.css", "categories.css", "customer.css", "storefront-ux.css", "catalog-ux.css", "checkout.css", "cart-ux.css", "panel.css", "theme.css", "jemeh.css", "ulduz.css", "hamid.css", "lenz.css"}
var storefrontScripts = []string{"jemeh.js", "ulduz.js", "hamid.js", "lenz.js", "iran-locations.js", "persian-date.js", "controls.js", "navigation.js", "auth.js", "payments.js", "variants.js", "storefront.js", "gapchi.js", "customer.js", "categories.js", "panel.js"}
var storefrontBundles = func() map[string][]byte {
	result := map[string][]byte{}
	for name, files := range map[string][]string{"storefront-bundle.css": storefrontStyles, "storefront-bundle.js": storefrontScripts} {
		var out bytes.Buffer
		for _, file := range files {
			body, err := storefrontFiles.ReadFile("assets/" + file)
			if err != nil {
				panic(err)
			}
			if strings.HasSuffix(name, ".js") {
				out.WriteString("\n;\n")
			}
			out.Write(body)
			out.WriteByte('\n')
		}
		result[name] = out.Bytes()
	}
	return result
}()
var storefrontVersion = func() string {
	hash := sha256.New()
	files := append(append(append([]string{}, storefrontStyles...), storefrontScripts...), "iliyw-favicon.svg", "iliyw-favicon.ico", "payments/sources.json")
	for _, name := range files {
		contents, err := storefrontFiles.ReadFile("assets/" + name)
		if err != nil {
			panic(err)
		}
		_, _ = hash.Write([]byte(name + "\x00"))
		_, _ = hash.Write(contents)
	}
	return fmt.Sprintf("%x", hash.Sum(nil))[:16]
}()

func (s *Server) pageRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		target := s.Favicon
		if target == "/assets/iliyw-favicon.svg" {
			target = "/assets/iliyw-favicon.ico"
		}
		if target == "" || !shop.LocalImage(target) {
			target = "/assets/favicon.svg"
		}
		w.Header().Set("Cache-Control", "public, max-age=3600")
		http.Redirect(w, r, target+"?v="+storefrontVersion, http.StatusFound)
	})
	for _, prefix := range []string{"/assets/images/", "/assets/payments/"} {
		m.Handle("GET "+prefix, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "public, max-age=3600")
			http.FileServer(http.FS(storefrontFiles)).ServeHTTP(w, r)
		}))
	}
	for _, path := range []string{"/", "/shop", "/search", "/categories", "/flashsales", "/outlet", "/brands", "/manufacturers", "/login", "/cart", "/order", "/checkout", "/account", "/seller", "/admin", "/seller/{rest...}", "/admin/{rest...}", "/collections/{slug}", "/category/{slug}", "/pages/{slug}", "/blog", "/blog/{slug}", "/payment/result", "/demo-payment/{id}"} {
		pattern := "GET " + path
		if path == "/" {
			pattern = "GET /{$}"
		}
		m.HandleFunc(pattern, s.page)
	}
}
func (s *Server) asset(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if body, ok := storefrontBundles[name]; ok {
		if strings.HasSuffix(name, ".css") {
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
		} else {
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		}
		w.Header().Set("Cache-Control", "public, max-age=3600")
		if r.URL.Query().Get("v") == storefrontVersion {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		w.Header().Set("ETag", `"`+storefrontVersion+"-"+name+`"`)
		http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(body))
		return
	}
	if _, err := fs.Stat(storefrontFiles, "assets/"+name); err == nil {
		w.Header().Set("Cache-Control", "public, max-age=3600")
		http.FileServer(http.FS(storefrontFiles)).ServeHTTP(w, r)
		return
	}
	productImage(w, r)
}
func (s *Server) page(w http.ResponseWriter, r *http.Request) {
	settings := shop.Settings{Name: "فروشگاه"}
	if s.Catalog != nil {
		if value, err := s.Catalog.Config(r.Context()); err == nil && value.Name != "" {
			settings = value
		}
	} else if s.App != nil {
		if value, err := s.App.Settings(r.Context()); err == nil && value.Name != "" {
			settings = value
		}
	}
	panel := strings.HasPrefix(r.URL.Path, "/seller") || strings.HasPrefix(r.URL.Path, "/admin")
	if !panel && settings.Modules["try-it-on"] {
		csp := w.Header().Get("Content-Security-Policy")
		w.Header().Set("Content-Security-Policy", strings.Replace(csp, "script-src 'self';", "script-src 'self' 'wasm-unsafe-eval'; worker-src 'self' blob:;", 1))
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if panel || strings.HasPrefix(r.URL.Path, "/account") || strings.HasPrefix(r.URL.Path, "/checkout") {
		w.Header().Set("Cache-Control", "private, no-store")
	}
	favicon := settings.Logo
	if s.Favicon != "" && shop.LocalImage(s.Favicon) {
		favicon = s.Favicon
	}
	if favicon == "" || !shop.LocalImage(favicon) {
		favicon = "/assets/favicon.svg"
	}
	touchIcon := ""
	if settings.Logo != "" && shop.LocalImage(settings.Logo) {
		touchIcon = settings.Logo
	}
	themeMode := settings.Theme.Defaults().Mode
	if panel {
		themeMode = "light"
	}
	storeTemplate := settings.Theme.Template
	if panel {
		storeTemplate = ""
	}
	content, bootstrap := s.publicSSR(r, settings)
	meta := s.metadata(r, settings, bootstrap)
	var boot ssrBootstrap
	_ = json.Unmarshal([]byte(bootstrap), &boot)
	w.Header().Set("X-Robots-Tag", meta.Robots)
	if boot.Status >= 400 {
		w.WriteHeader(boot.Status)
	}
	_ = storefrontPage.ExecuteTemplate(w, "page.html", map[string]any{"StoreTemplate": storeTemplate, "Favicon": favicon, "TouchIcon": touchIcon, "SEO": meta, "Name": settings.Name, "ThemeColor": settings.Theme.Defaults().Primary, "ThemeMode": themeMode, "Panel": panel, "Version": storefrontVersion, "Content": content, "BootstrapJSON": bootstrap})
}
