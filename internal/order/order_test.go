package order

import "testing"

func TestMarkDelivered(t *testing.T) {
	ord := Order{}
	ord.MarkDelivered()

	if !ord.IsDelivered {
		t.Fatal("expected order to be marked delivered")
	}
}
