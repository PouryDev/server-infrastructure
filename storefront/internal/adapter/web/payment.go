package web

import (
	"html/template"
	"net/http"
	"net/url"
	"strings"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

var taraHandoff = template.Must(template.New("tara-handoff").Parse(`<!doctype html><html lang="fa" dir="rtl"><meta charset="utf-8"><title>پرداخت با تارا</title><form method="post" action="{{.Target}}"><input type="hidden" name="username" value="{{.Username}}"><input type="hidden" name="token" value="{{.Token}}"><button type="submit">ادامه در تارا</button></form></html>`))

func (s *Server) paymentRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /payment/callback/{id}", s.callback)
	m.HandleFunc("POST /payment/callback/{id}", s.callback)
	m.HandleFunc("GET /payment/redirect/{id}", s.protected(s.paymentRedirect, false))
	if s.Demo {
		m.HandleFunc("GET /payment/demo/{id}", s.protected(s.demoPayment, false))
		m.HandleFunc("POST /api/payment/demo/{id}", s.protected(s.confirmDemoPayment, false))
	}
}

func (s *Server) callback(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		jsonOut(w, http.StatusBadRequest, map[string]string{"status": "invalid_callback"})
		return
	}
	order, err := s.App.PaymentOrder(r.Context(), r.PathValue("id"))
	if err != nil {
		failure(w, err)
		return
	}
	authority := r.FormValue("Authority")
	if authority == "" {
		authority = r.FormValue("trackId")
	}
	if authority != "" && authority != order.Authority {
		jsonOut(w, http.StatusBadRequest, map[string]string{"status": "invalid_binding"})
		return
	}
	values := make(map[string]string, len(r.Form)+1)
	for key := range r.Form {
		values[key] = r.FormValue(key)
	}
	values["ip"] = r.Header.Get("X-Real-IP")
	if err = s.App.AcceptCallback(r.Context(), order.ID, values); err == nil {
		_, err = s.App.Verify(r.Context(), order.ID)
	}
	if err != nil {
		if strings.Contains(r.Header.Get("Accept"), "text/html") {
			http.Redirect(w, r, "/payment/result?order="+url.QueryEscape(order.ID), http.StatusSeeOther)
			return
		}
		jsonOut(w, http.StatusUnprocessableEntity, map[string]string{"status": "unverified"})
		return
	}
	if strings.Contains(r.Header.Get("Accept"), "text/html") {
		http.Redirect(w, r, "/payment/result?order="+url.QueryEscape(order.ID), http.StatusSeeOther)
		return
	}
	jsonOut(w, http.StatusOK, map[string]string{"status": "verified"})
}

func (s *Server) paymentRedirect(w http.ResponseWriter, r *http.Request, user shop.User) {
	id := r.PathValue("id")
	order, err := s.App.CustomerOrder(r.Context(), user, id)
	if err != nil {
		failure(w, err)
		return
	}
	if order.Gateway != "tara" {
		failure(w, shop.ErrForbidden)
		return
	}
	target, fields, err := s.App.PaymentForm(r.Context(), user, id)
	if err != nil {
		failure(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = taraHandoff.Execute(w, map[string]string{"Target": target, "Username": fields["username"], "Token": fields["token"]})
}

func (s *Server) demoPayment(w http.ResponseWriter, r *http.Request, user shop.User) {
	order, err := s.App.CustomerOrder(r.Context(), user, r.PathValue("id"))
	if err != nil {
		failure(w, err)
		return
	}
	if order.Gateway != "demo" {
		failure(w, shop.ErrForbidden)
		return
	}
	jsonOut(w, http.StatusOK, map[string]string{
		"orderId": order.ID, "status": order.Status, "paymentStatus": order.PaymentStatus,
		"confirmationPath": "/api/payment/demo/" + order.ID,
	})
}

func (s *Server) confirmDemoPayment(w http.ResponseWriter, r *http.Request, user shop.User) {
	order, err := s.App.CustomerOrder(r.Context(), user, r.PathValue("id"))
	if err != nil {
		failure(w, err)
		return
	}
	if order.Gateway != "demo" {
		failure(w, shop.ErrForbidden)
		return
	}
	order, err = s.App.Verify(r.Context(), order.ID)
	if err != nil {
		failure(w, err)
		return
	}
	jsonOut(w, http.StatusOK, map[string]string{
		"orderId": order.ID, "status": order.Status, "paymentStatus": order.PaymentStatus,
		"redirect": "/api/orders/" + order.ID,
	})
}
