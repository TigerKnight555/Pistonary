package maint

import (
	"testing"
	"time"
)

func TestVisitDateRange(t *testing.T) {
	types := map[int64]Type{1: {ID: 1, Key: "brakes", Label: "Bremsen"}}
	today := time.Now().Format(time.DateOnly)
	far := time.Now().AddDate(15, 0, 0).Format(time.DateOnly)
	for _, c := range []struct {
		date, due string
		ok        bool
	}{
		{today, "", true},
		{today, far, true},
		{far, "", false},
		{"0026-01-01", "", false},
		{today, "9999-01-01", false},
		{today, "1899-12-31", false},
	} {
		due := c.due
		in := VisitInput{Date: c.date, Items: []ItemInput{{TypeID: 1, DueDate: &due}}}
		if got := in.normalize(types) == nil; got != c.ok {
			t.Errorf("%s/%s: %v", c.date, c.due, got)
		}
	}
}
