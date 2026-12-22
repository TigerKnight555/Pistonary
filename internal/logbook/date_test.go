package logbook

import "testing"

func TestNormalizeDateRange(t *testing.T) {
	cents := int64(1)
	for _, d := range []string{"0026-01-01", "9999-01-01"} {
		e := EventInput{Title: "x", Type: "other", Date: d}
		x := ExpenseInput{Description: "x", Date: d, AmountCents: &cents}
		if e.Normalize() == nil || x.Normalize() == nil {
			t.Errorf("%s angenommen", d)
		}
	}
}
