package fuel

import "testing"

func TestNormalizeDateRange(t *testing.T) {
	for _, d := range []string{"0026-01-01", "9999-01-01"} {
		in := Input{Date: d, Liters: 1}
		if err := in.Normalize(); err == nil {
			t.Errorf("%s angenommen", d)
		}
	}
}
