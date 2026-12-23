package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/TigerKnight555/Pistonary/internal/httpx"
	"github.com/TigerKnight555/Pistonary/internal/httpx/httpxtest"
	"github.com/TigerKnight555/Pistonary/internal/storage/storagetest"
)

func TestLimiterCapKeepsBlockedKeys(t *testing.T) {
	l := limiter{size: 3}
	now := time.Now()
	for range 3 {
		l.take("gesperrt", 2, now)
	}
	for i := range 20 {
		l.take(fmt.Sprint("fremd", i), 2, now)
	}
	if len(l.hits) > 3 {
		t.Fatalf("Map wächst: %d", len(l.hits))
	}
	if l.take("gesperrt", 2, now) {
		t.Fatal("die Flut hat die Sperre aufgehoben")
	}
}

func TestLimiterFullOfBlockedKeys(t *testing.T) {
	l := limiter{size: 2}
	now := time.Now()
	for _, k := range []string{"a", "a", "b", "b"} {
		l.take(k, 1, now)
	}
	if l.take("c", 1, now) {
		t.Fatal("ohne freien Platz wird abgelehnt")
	}
	if !l.take("c", 1, now.Add(window)) {
		t.Fatal("abgelaufene Einträge machen Platz")
	}
}

func TestSender(t *testing.T) {
	proxies := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("::1/128")}
	for _, c := range []struct {
		remote string
		xff    []string
		trust  []netip.Prefix
		want   string
	}{
		{"203.0.113.5:1234", []string{"198.51.100.1"}, nil, "203.0.113.5"},
		{"203.0.113.5:1234", []string{"198.51.100.1"}, proxies, "203.0.113.5"},
		{"10.0.0.2:1234", []string{"198.51.100.1"}, proxies, "198.51.100.1"},
		{"10.0.0.2:1234", []string{"6.6.6.6, 198.51.100.1, 10.0.0.3"}, proxies, "198.51.100.1"},
		{"10.0.0.2:1234", []string{"6.6.6.6", "198.51.100.1:5555"}, proxies, "198.51.100.1"},
		{"10.0.0.2:1234", nil, proxies, "10.0.0.2"},
		{"10.0.0.2:1234", []string{"198.51.100.1, unsinn"}, proxies, "10.0.0.2"},
		{"[::1]:1234", []string{"2001:db8:1:2:aaaa::1"}, proxies, "2001:db8:1:2::/64"},
		{"[2001:db8:1:2:bbbb::9]:1", nil, nil, "2001:db8:1:2::/64"},
		{"[::ffff:192.0.2.7]:1", nil, nil, "192.0.2.7"},
	} {
		r := httptest.NewRequest("POST", "/", nil)
		r.RemoteAddr = c.remote
		for _, v := range c.xff {
			r.Header.Add("X-Forwarded-For", v)
		}
		if got := (&Handler{TrustedProxies: c.trust}).sender(r); got != c.want {
			t.Errorf("%s %v: %s, erwartet %s", c.remote, c.xff, got, c.want)
		}
	}
}

func TestLongEmailIsNotCounted(t *testing.T) {
	s := NewStore(storagetest.Open(t).DB)
	s.cost = bcrypt.MinCost
	h := &Handler{Store: s, AllowSignup: true}
	mux := http.NewServeMux()
	h.Routes(mux)
	long := strings.Repeat("a", 250) + "@b.de"
	rec := httpxtest.Call(t, httpx.JSONOnly(mux), "POST", "/api/auth/login", map[string]string{"email": long, "password": "geheim123"}, nil)
	if rec.Code != http.StatusUnauthorized || len(h.limit.hits) != 0 {
		t.Fatalf("lange E-Mail: %d, %d Einträge", rec.Code, len(h.limit.hits))
	}
	if _, err := s.Register(t.Context(), "A", long, "geheim123"); err == nil {
		t.Fatal("lange E-Mail registriert")
	}
}

func TestSenderLimitAcrossAccounts(t *testing.T) {
	h := newHandler(t, false)
	httpxtest.Call(t, h, "POST", "/api/auth/register", creds, nil)
	for i := 1; i < maxPerSender; i++ {
		rec := httpxtest.Call(t, h, "POST", "/api/auth/login",
			map[string]string{"email": fmt.Sprintf("n%d@example.org", i), "password": "geheim123"}, nil)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("Versuch %d: %d", i, rec.Code)
		}
	}
	for _, path := range []string{"/api/auth/login", "/api/auth/register"} {
		if rec := httpxtest.Call(t, h, "POST", path, creds, nil); rec.Code != http.StatusTooManyRequests {
			t.Fatalf("%s: %d", path, rec.Code)
		}
	}
}

func TestClosedSignupDoesNotHash(t *testing.T) {
	s := newStore(t)
	if _, err := s.Register(t.Context(), "A", "a@example.org", "geheim123"); err != nil {
		t.Fatal(err)
	}
	for range cap(s.crypt) {
		s.crypt <- struct{}{}
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if _, err := s.SignUp(ctx, "B", "b@example.org", "geheim123", false); !errors.Is(err, ErrSignupClosed) {
		t.Fatalf("geschlossen: %v", err)
	}
	cancel()
	if _, err := s.Authenticate(ctx, "a@example.org", "geheim123"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Warten auf bcrypt muss abbrechbar sein: %v", err)
	}
}
