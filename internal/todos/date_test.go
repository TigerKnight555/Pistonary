package todos

import (
	"testing"
	"time"
)

func TestNormalizeDateRange(t *testing.T) {
	far := time.Now().AddDate(15, 0, 0).Format(time.DateOnly)
	for d, ok := range map[string]bool{far: true, "1899-12-31": false, "9999-01-01": false} {
		in := Input{Title: "x", Until: &d}
		if got := in.Normalize() == nil; got != ok {
			t.Errorf("%s: %v", d, got)
		}
	}
}
