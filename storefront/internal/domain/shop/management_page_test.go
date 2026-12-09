package shop

import "testing"

func TestManagementOrderPaymentGroups(t *testing.T) {
	for _, payment := range []string{"", "paid", "unpaid"} {
		q, err := (ManagementQuery{Payment: payment}).Normalized("orders")
		want := payment
		if want == "" {
			want = "paid"
		}
		if err != nil || q.Payment != want || q.Page != 1 || q.Limit != 25 {
			t.Fatalf("payment %q: %+v %v", payment, q, err)
		}
	}
	for _, payment := range []string{"all", "pending", "refunded", "PAID", "paid,unpaid"} {
		if _, err := (ManagementQuery{Payment: payment}).Normalized("orders"); err != ErrInvalid {
			t.Fatalf("payment %q must not bypass order segregation: %v", payment, err)
		}
	}
}
