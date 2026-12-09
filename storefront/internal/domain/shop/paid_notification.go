package shop

import "strings"

// PaidOrderNotificationEligible checks payment state at the delivery boundary.
// The durable event must also originate from the gateway verification workflow;
// that provenance is enforced when the outbox row is enqueued and claimed.
func PaidOrderNotificationEligible(order Order) bool {
	return order.PaymentStatus == "paid" && order.Gateway != "" && order.Gateway != "free" &&
		order.Quote.Total > 0 && strings.TrimSpace(order.Authority) != "" && strings.TrimSpace(order.Reference) != ""
}
