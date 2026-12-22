package cars

import "testing"

func TestNormalizePurchaseDateRange(t *testing.T) {
	for d, ok := range map[string]bool{"2020-05-01": true, "0020-05-01": false, "9999-01-01": false} {
		in := Input{Manufacturer: "a", Model: "b", PurchaseDate: &d}
		if got := in.Normalize() == nil; got != ok {
			t.Errorf("%s: %v", d, got)
		}
	}
}
