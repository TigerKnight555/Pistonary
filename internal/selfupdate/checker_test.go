package selfupdate

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const releasesJSON = `[
 {"tag_name":"v2.2.0-rc1","name":"RC","body":"","html_url":"u0","published_at":"2026-12-03T10:00:00Z","draft":false,"prerelease":true},
 {"tag_name":"v2.1.0","name":"2.1","body":"Neu: Tankbuch","html_url":"u1","published_at":"2026-12-02T10:00:00Z","draft":false,"prerelease":false},
 {"tag_name":"v3.0.0","name":"Entwurf","body":"","html_url":"u2","published_at":"","draft":true,"prerelease":false},
 {"tag_name":"v2.0.0","name":"2.0","body":"","html_url":"u3","published_at":"2026-12-01T10:00:00Z","draft":false,"prerelease":false},
 {"tag_name":"v1-legacy","name":"alt","body":"","html_url":"u4","published_at":"2025-12-01T10:00:00Z","draft":false,"prerelease":false}
]`

func fakeGitHub(t *testing.T, status int, body string) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/owner/repo/releases" {
			t.Errorf("unerwarteter Pfad %s", r.URL.Path)
		}
		if r.Header.Get("User-Agent") == "" {
			t.Error("User-Agent fehlt")
		}
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func newTestChecker(srv *httptest.Server, current string) *Checker {
	c := NewChecker("owner/repo", "", current)
	c.APIBase = srv.URL
	c.Now = func() time.Time { return time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC) }
	return c
}

func TestCheckPicksNewestStableRelease(t *testing.T) {
	c := newTestChecker(fakeGitHub(t, 200, releasesJSON), "v2.0.0")
	if err := c.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	s := c.Status()
	if s.Latest == nil || s.Latest.Tag != "v2.1.0" || s.Latest.Notes != "Neu: Tankbuch" || !s.Newer {
		t.Fatalf("Status: %+v / %+v", s, s.Latest)
	}
	if s.CheckedAt != "2026-12-05T08:00:00Z" || s.Error != "" || s.Current != "v2.0.0" {
		t.Fatalf("Status: %+v", s)
	}
}

func TestCheckNoNewerVersion(t *testing.T) {
	c := newTestChecker(fakeGitHub(t, 200, releasesJSON), "v2.1.0")
	if err := c.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s := c.Status(); s.Newer {
		t.Fatalf("v2.1.0 läuft schon, trotzdem Update angeboten: %+v", s)
	}
}

func TestCheckGitHubError(t *testing.T) {
	c := newTestChecker(fakeGitHub(t, 403, `{"message":"rate limit"}`), "v2.0.0")
	if err := c.Check(context.Background()); err == nil {
		t.Fatal("Fehler erwartet")
	}
	if s := c.Status(); !strings.Contains(s.Error, "403") || s.Latest != nil {
		t.Fatalf("Status nach Fehler: %+v", s)
	}
}
