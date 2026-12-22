package server

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/TigerKnight555/Pistonary/internal/httpx/httpxtest"
)

func TestDashboardFlow(t *testing.T) {
	h := newServer(t)
	a := register(t, h, "a@example.org")
	b := register(t, h, "b@example.org")
	car := createCar(t, h, a)
	path := func(s string) string { return fmt.Sprintf("/api/cars/%d/%s", car, s) }

	rec := httpxtest.Call(t, h, "POST", path("todos"), obj{"title": "Bremsen", "until": ""}, a)
	var todo struct{ ID int64 }
	if rec.Code != 201 || json.Unmarshal(rec.Body.Bytes(), &todo) != nil {
		t.Fatalf("anlegen: %d %s", rec.Code, rec.Body)
	}
	one := fmt.Sprintf("/api/todos/%d", todo.ID)
	visit := func(todoID int64) obj {
		return obj{"date": "2026-01-02", "todoId": todoID, "items": []obj{{"typeId": 1, "costCents": 500}}}
	}
	for _, c := range []struct {
		method, path string
		body         any
		foreign      bool
		want         int
	}{
		{"GET", path("todos"), nil, false, 200},
		{"GET", path("todos"), nil, true, 404},
		{"PUT", one, obj{"title": "Bremsen vorn", "typeId": 9}, false, 200},
		{"PUT", one, obj{"title": ""}, false, 400},
		{"DELETE", one, obj{}, true, 404},
		{"POST", path("visits"), visit(todo.ID + 99), false, 404},
		{"POST", path("visits"), visit(todo.ID), false, 201},
		{"DELETE", one, obj{}, false, 404},
		{"GET", path("costs?months=12"), nil, false, 200},
		{"GET", path("costs"), nil, true, 404},
		{"GET", path("costs?months=2"), nil, false, 400},
	} {
		who := a
		if c.foreign {
			who = b
		}
		if rec := httpxtest.Call(t, h, c.method, c.path, c.body, who); rec.Code != c.want {
			t.Errorf("%s %s: %d %s", c.method, c.path, rec.Code, rec.Body)
		}
	}
}
