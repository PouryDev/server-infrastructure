package shop

import (
	"slices"
	"strings"
	"unicode"
)

type ManagementQuery struct {
	Page    int
	Limit   int
	Q       string
	Status  string
	Payment string
}

func (q ManagementQuery) Normalized(kind string) (ManagementQuery, error) {
	if q.Page == 0 {
		q.Page = 1
	}
	if q.Limit == 0 {
		q.Limit = 25
	}
	q.Q = strings.TrimSpace(q.Q)
	if q.Status == "all" {
		q.Status = ""
	}
	if q.Page < 1 || q.Page > 100000 || q.Limit < 1 || q.Limit > 100 || len(q.Q) > 200 || strings.ContainsFunc(q.Q, unicode.IsControl) {
		return q, ErrInvalid
	}
	statuses := []string{"", "active", "draft", "out"}
	if kind == "orders" {
		statuses = []string{"", "awaiting_payment", "processing", "shipped", "ready_for_pickup", "completed", "canceled", "cancel_pending", "expired", "payment_review", "payment_failed"}
		if q.Payment == "" {
			q.Payment = "paid"
		}
		if q.Payment != "paid" && q.Payment != "unpaid" {
			return q, ErrInvalid
		}
	}
	if !slices.Contains(statuses, q.Status) {
		return q, ErrInvalid
	}
	return q, nil
}

type ManagementPage struct {
	Total   int  `json:"total"`
	Page    int  `json:"page"`
	Limit   int  `json:"limit"`
	HasMore bool `json:"hasMore"`
}

type ManagementProductsPage struct {
	Products []Product `json:"products"`
	ManagementPage
}

type ManagementOrdersPage struct {
	Orders []Order `json:"orders"`
	ManagementPage
}
