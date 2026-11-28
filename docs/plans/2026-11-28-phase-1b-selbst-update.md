# Pistonary – Phase 1b „Selbst-Update" Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Ein Admin sieht in Pistonary die laufende Version, neue GitHub-Releases mit Notizen und kann per Knopf aktualisieren; ein Host-Watcher checkt den Release-Tag aus und baut den Container neu.

**Architecture:** Wie MSM (`internal/selfupdate`, `deploy/host-watcher`): Der Container prüft GitHub-Releases, sichert vor dem Update die Datenbank (`VACUUM INTO`) und schreibt den Ziel-Tag in eine Signaldatei in einem gemounteten Ordner. Ein systemd-Path-Unit auf dem Host startet ein Skript, das `git checkout <tag>` und `docker compose up -d --build` ausführt. Der Container braucht keinen Docker-Socket. Grundlage: Abschnitt „Selbst-Update (Phase 1b)" in `docs/specs/2026-11-28-remake-architektur.md`.

**Tech Stack:** Go 1.26 (net/http, net/http/httptest), SQLite `VACUUM INTO`, Svelte 5, POSIX-sh + systemd, Docker Compose.

## Global Constraints

- Alle Regeln aus Phase 1 gelten weiter (Go-Modul, keine neuen Go-Abhängigkeiten, Fehler `{"error": "<deutscher Text>"}`, JSON-only bei schreibenden Requests, deutsche Oberfläche, Testdaten `test@example.org`).
- Release-Tags nur exakt `^v(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})$` – geprüft im Container **und** im Host-Skript.
- Kein Downgrade: angeboten wird nur ein Release, das neuer als die laufende Version ist. Eine Nicht-Release-Version (z. B. `dev`) gilt als älter als jedes Release.
- Drafts und Pre-Releases werden ignoriert.
- Signaldatei `selfupdate.request`, Inhalt `<tag>\n`; Container-Pfad `/signal` (`PISTONARY_SIGNAL_DIR`), Host-Pfad `<repo>/host-signal`, Besitzer UID 10001.
- Vor jedem Signal ein Datenbank-Backup unter `<DataDir>/backups/pre-update-<alt>-<neu>-<UTC-Zeit>.db`. Schlägt es fehl, kein Signal.
- Nur Admins (`users.is_admin`) sehen und benutzen „System"/Update. Der erste registrierte Benutzer wird Admin.
- Release-Check alle 6 Stunden und auf Knopfdruck; Standard-Repo `TigerKnight555/Pistonary`.
- Oberfläche wartet nach dem Klick bis zu 10 Minuten (Abfrage alle 3 s) auf eine andere Version.
- Host-Skript: Signaldatei älter als 10 Minuten verwerfen, git als Besitzer des Repo-Ordners, `git fetch` mit `timeout 600`, Protokoll `/var/log/pistonary-selfupdate.log` + Journal (`logger -t pistonary-selfupdate`). Schlägt der Build fehl, Repo zurück auf den vorherigen Stand.
- Der Container erhält **keinen** Docker-Socket und keine zusätzlichen Rechte.

## Dateistruktur

```
internal/storage/migrations/0003_admin.sql     is_admin-Spalte
internal/storage/db.go (+_test)                BackupTo
internal/auth/store.go, handler.go (+_test)    IsAdmin, RequireAdmin
internal/config/config.go (+_test)             UpdateRepo, GitHubToken, SignalDir, UpdateAPI
internal/selfupdate/semver.go (+_test)         ValidTag, Newer
internal/selfupdate/checker.go (+_test)        GitHub-Releases abfragen
internal/selfupdate/updater.go (+_test)        Backup + Signaldatei
internal/system/handler.go                     /api/system/*
internal/server/server.go (+_test)             Wiring, Integrationstest
cmd/pistonary/main.go                          Checker-Loop starten
web/src/lib/update.js (+.test.js)              waitForVersion
web/src/lib/icons.js                           ICON.settings
web/src/views/System.svelte                    Version/Update-Seite
web/src/components/Layout.svelte, App.svelte   Navigation/Route nur für Admins
deploy/host-watcher/pistonary-selfupdate-watcher.sh
deploy/host-watcher/install.sh
deploy/host-watcher/test-watcher.sh            Skript-Test (als root in WSL/Linux)
docker-compose.yml, .dockerignore, .gitignore, README.md
```

---

### Task 1: Admin-Rolle

**Files:**
- Create: `internal/storage/migrations/0003_admin.sql`
- Modify: `internal/auth/store.go`, `internal/auth/handler.go`, `internal/auth/store_test.go`, `internal/auth/handler_test.go`, `internal/storage/db_test.go`

**Interfaces:**
- Produces: Spalte `users.is_admin` (0/1); `auth.User.IsAdmin bool` (JSON `isAdmin`), gesetzt von `Register`, `Authenticate`, `UserBySession`; `(*auth.Handler).RequireAdmin(next http.Handler) http.Handler` (401 ohne Login, 403 `{"error":"Nur für Administratoren."}` ohne Admin-Recht)

- [ ] **Step 1: Migration** – `internal/storage/migrations/0003_admin.sql`

```sql
ALTER TABLE users ADD COLUMN is_admin INTEGER NOT NULL DEFAULT 0 CHECK (is_admin IN (0, 1));

-- Bestehende Installation: der älteste Benutzer wird Admin.
UPDATE users SET is_admin = 1 WHERE id = (SELECT MIN(id) FROM users);
```

- [ ] **Step 2: Failing Test für die Migration auf Bestandsdaten** – an `internal/storage/db_test.go` anhängen

```go
func TestAdminMigrationPromotesOldestUser(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	// Stand vor 0003 nachstellen: Spalte entfernen ist in SQLite umständlich,
	// daher Migration 0003 zurücknehmen und Benutzer ohne Admin anlegen.
	for _, q := range []string{
		`DELETE FROM schema_migrations WHERE version = 3`,
		`ALTER TABLE users DROP COLUMN is_admin`,
		`INSERT INTO users(name, email, password_hash) VALUES('A', 'a@example.org', 'x'), ('B', 'b@example.org', 'x')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	db.Close()

	db, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query(`SELECT email, is_admin FROM users ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]int{}
	for rows.Next() {
		var email string
		var admin int
		if err := rows.Scan(&email, &admin); err != nil {
			t.Fatal(err)
		}
		got[email] = admin
	}
	if got["a@example.org"] != 1 || got["b@example.org"] != 0 {
		t.Fatalf("is_admin: %v", got)
	}
}
```

- [ ] **Step 3: Test laufen lassen**

Run: `go test ./internal/storage/ -run TestAdminMigration`
Expected: vor Step 1 FAIL (`no such column: is_admin`); mit Migration aus Step 1 PASS. (Step 1 zuerst anlegen ist erlaubt, der Test prüft dann direkt das Verhalten – RED zeigen, indem die Migrationsdatei kurz umbenannt wird, z. B. `0003_admin.sql.off`, Test laufen lassen, zurückbenennen.)

- [ ] **Step 4: Failing Tests für Store und Handler**

An `internal/auth/store_test.go` anhängen:

```go
func TestFirstUserIsAdmin(t *testing.T) {
	s := newStore(t)
	a, err := s.Register(ctx, "A", "a@example.org", "geheim123")
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Register(ctx, "B", "b@example.org", "geheim123")
	if err != nil {
		t.Fatal(err)
	}
	if !a.IsAdmin || b.IsAdmin {
		t.Fatalf("Register: a=%v b=%v", a.IsAdmin, b.IsAdmin)
	}
	if u, _ := s.Authenticate(ctx, "a@example.org", "geheim123"); !u.IsAdmin {
		t.Fatal("Authenticate verliert IsAdmin")
	}
	token, _ := s.CreateSession(ctx, b.ID)
	if u, _ := s.UserBySession(ctx, token); u.IsAdmin || u.ID != b.ID {
		t.Fatalf("UserBySession: %+v", u)
	}
}
```

An `internal/auth/handler_test.go` anhängen:

```go
func TestRequireAdmin(t *testing.T) {
	s := NewStore(storagetest.Open(t).DB)
	s.cost = bcrypt.MinCost
	h := &Handler{Store: s, AllowSignup: true}
	mux := http.NewServeMux()
	h.Routes(mux)
	mux.Handle("GET /admin-only", h.RequireAdmin(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})))
	srv := httpx.JSONOnly(mux)

	admin := httpxtest.Call(t, srv, "POST", "/api/auth/register",
		map[string]string{"name": "A", "email": "a@example.org", "password": "geheim123"}, nil).Result().Cookies()
	other := httpxtest.Call(t, srv, "POST", "/api/auth/register",
		map[string]string{"name": "B", "email": "b@example.org", "password": "geheim123"}, nil).Result().Cookies()

	if rec := httpxtest.Call(t, srv, "GET", "/admin-only", nil, nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("ohne Login: %d", rec.Code)
	}
	if rec := httpxtest.Call(t, srv, "GET", "/admin-only", nil, other); rec.Code != http.StatusForbidden {
		t.Errorf("Nicht-Admin: %d", rec.Code)
	}
	if rec := httpxtest.Call(t, srv, "GET", "/admin-only", nil, admin); rec.Code != http.StatusNoContent {
		t.Errorf("Admin: %d", rec.Code)
	}
	me := httpxtest.Call(t, srv, "GET", "/api/auth/me", nil, admin)
	if !strings.Contains(me.Body.String(), `"isAdmin":true`) {
		t.Errorf("me: %s", me.Body)
	}
}
```

- [ ] **Step 5: Tests laufen lassen**

Run: `go test ./internal/auth/`
Expected: FAIL, `u.IsAdmin undefined` / `h.RequireAdmin undefined`

- [ ] **Step 6: Implementierung** – `internal/auth/store.go`

`User` erweitern:
```go
type User struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Email   string `json:"email"`
	IsAdmin bool   `json:"isAdmin"`
}
```

In `Register` das INSERT und die Rückgabe ersetzen (der erste Benutzer wird Admin; mit einer einzigen DB-Verbindung ist das atomar):
```go
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO users(name, email, password_hash, is_admin)
		 VALUES(?, ?, ?, (SELECT COUNT(*) = 0 FROM users))`, name, email, string(hash))
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return User{}, ErrEmailTaken
		}
		return User{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return User{}, err
	}
	u := User{ID: id, Name: name, Email: email}
	err = s.db.QueryRowContext(ctx, `SELECT is_admin FROM users WHERE id = ?`, id).Scan(&u.IsAdmin)
	return u, err
```

In `Authenticate`: `SELECT id, name, email, is_admin, password_hash FROM users WHERE email = ?` und `.Scan(&u.ID, &u.Name, &u.Email, &u.IsAdmin, &hash)`.

In `UserBySession`: `SELECT u.id, u.name, u.email, u.is_admin FROM sessions s JOIN users u ...` und `.Scan(&u.ID, &u.Name, &u.Email, &u.IsAdmin)`.

`internal/auth/handler.go` – nach `Require` einfügen:
```go
// RequireAdmin lässt nur angemeldete Admins durch.
func (h *Handler) RequireAdmin(next http.Handler) http.Handler {
	return h.Require(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, _ := UserFrom(r.Context()); !u.IsAdmin {
			httpx.WriteError(w, http.StatusForbidden, "Nur für Administratoren.")
			return
		}
		next.ServeHTTP(w, r)
	}))
}
```

- [ ] **Step 7: Tests laufen lassen**

Run: `go test ./internal/...`
Expected: alle `ok`

- [ ] **Step 8: Commit**

```powershell
git add internal/storage/migrations/0003_admin.sql internal/storage/db_test.go internal/auth
git commit -m "feat(auth): Admin-Rolle, erster Benutzer wird Admin"
```

---

### Task 2: Datenbank-Backup

**Files:**
- Modify: `internal/storage/db.go`, `internal/storage/db_test.go`

**Interfaces:**
- Produces: `(*storage.DB).BackupTo(path string) error` – konsistente Kopie per `VACUUM INTO`, legt fehlende Ordner an, Fehler wenn `path` schon existiert

- [ ] **Step 1: Failing Test** – an `internal/storage/db_test.go` anhängen

```go
func TestBackupTo(t *testing.T) {
	dir := t.TempDir()
	db, err := Open(filepath.Join(dir, "live.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`INSERT INTO users(name, email, password_hash) VALUES('A', 'a@example.org', 'x')`); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "backups", "copy.db")
	if err := db.BackupTo(target); err != nil {
		t.Fatal(err)
	}
	if err := db.BackupTo(target); err == nil {
		t.Fatal("zweites Backup auf denselben Pfad muss fehlschlagen")
	}
	cp, err := Open(target)
	if err != nil {
		t.Fatal(err)
	}
	defer cp.Close()
	var n int
	cp.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n)
	if n != 1 {
		t.Fatalf("Backup enthält %d Benutzer", n)
	}
}
```

- [ ] **Step 2: Test laufen lassen**

Run: `go test ./internal/storage/ -run TestBackupTo`
Expected: FAIL, `db.BackupTo undefined`

- [ ] **Step 3: Implementierung** – an `internal/storage/db.go` anhängen (Imports `os`, `path/filepath` ergänzen)

```go
// BackupTo schreibt eine konsistente Kopie der Datenbank nach path (VACUUM INTO).
// Fehlende Ordner werden angelegt; existiert path schon, schlägt es fehl.
func (db *DB) BackupTo(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("Backup-Datei %s existiert bereits", path)
	}
	_, err := db.Exec(`VACUUM INTO ?`, path)
	return err
}
```

- [ ] **Step 4: Test laufen lassen**

Run: `go test ./internal/storage/`
Expected: `ok`

- [ ] **Step 5: Commit**

```powershell
git add internal/storage/db.go internal/storage/db_test.go
git commit -m "feat(storage): Backup per VACUUM INTO"
```

---

### Task 3: Versionsvergleich und Release-Check

**Files:**
- Create: `internal/selfupdate/semver.go`, `internal/selfupdate/semver_test.go`, `internal/selfupdate/checker.go`, `internal/selfupdate/checker_test.go`

**Interfaces:**
- Produces:
  - `selfupdate.ValidTag(tag string) bool`, `selfupdate.Newer(candidate, current string) bool`
  - `selfupdate.Release{Tag "tag", Name "name", Notes "notes", URL "url", PublishedAt "publishedAt"}`
  - `selfupdate.Status{Current "current", Latest *Release "latest", Newer "newer", CheckedAt "checkedAt" (RFC3339, omitempty), Error "error" (omitempty), Enabled "enabled", Pending "pending" (omitempty)}`
  - `selfupdate.NewChecker(repo, token, current string) *Checker` mit exportierten Feldern `APIBase` (Default `https://api.github.com`), `HTTP *http.Client`, `Now func() time.Time`
  - `(*Checker).Check(ctx) error`, `(*Checker).Status() Status` (ohne Enabled/Pending), `(*Checker).Run(ctx, every time.Duration)`

- [ ] **Step 1: Failing Tests** – `internal/selfupdate/semver_test.go`

```go
package selfupdate

import "testing"

func TestValidTag(t *testing.T) {
	ok := []string{"v2.0.0", "v10.20.30", "v0.0.1"}
	bad := []string{"", "2.0.0", "v2.0", "v2.0.0-rc1", "v1-legacy", "v02.0.0", "v2.0.0;rm -rf", "v2.0.0\n", "v1234567.0.0"}
	for _, s := range ok {
		if !ValidTag(s) {
			t.Errorf("%q sollte gültig sein", s)
		}
	}
	for _, s := range bad {
		if ValidTag(s) {
			t.Errorf("%q sollte ungültig sein", s)
		}
	}
}

func TestNewer(t *testing.T) {
	cases := []struct {
		cand, cur string
		want      bool
	}{
		{"v2.0.1", "v2.0.0", true},
		{"v2.1.0", "v2.0.9", true},
		{"v10.0.0", "v9.9.9", true},
		{"v2.0.0", "v2.0.0", false},
		{"v1.9.0", "v2.0.0", false},
		{"v2.0.0", "dev", true},
		{"v1-legacy", "v2.0.0", false},
		{"v2.0.0-rc1", "dev", false},
	}
	for _, c := range cases {
		if got := Newer(c.cand, c.cur); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, erwartet %v", c.cand, c.cur, got, c.want)
		}
	}
}
```

`internal/selfupdate/checker_test.go`:

```go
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
```

- [ ] **Step 2: Tests laufen lassen**

Run: `go test ./internal/selfupdate/`
Expected: FAIL, `undefined: ValidTag` / `undefined: NewChecker`

- [ ] **Step 3: Implementierung** – `internal/selfupdate/semver.go`

```go
// Package selfupdate prüft GitHub auf neue Pistonary-Releases und stößt das
// Update über eine Signaldatei für den Host-Watcher an (Muster wie MSM).
package selfupdate

import (
	"regexp"
	"strconv"
)

// Nur exakte Release-Tags: der Wert landet auf dem Host in git-Befehlen.
var tagRe = regexp.MustCompile(`^v(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})$`)

func ValidTag(tag string) bool { return tagRe.MatchString(tag) }

func parse(tag string) ([3]int, bool) {
	m := tagRe.FindStringSubmatch(tag)
	if m == nil {
		return [3]int{}, false
	}
	var v [3]int
	for i := range v {
		v[i], _ = strconv.Atoi(m[i+1])
	}
	return v, true
}

// Newer meldet, ob candidate eine höhere Release-Version als current ist.
// Eine Nicht-Release-Version (z. B. "dev") gilt als älter als jedes Release.
func Newer(candidate, current string) bool {
	c, ok := parse(candidate)
	if !ok {
		return false
	}
	cur, ok := parse(current)
	if !ok {
		return true
	}
	for i := range c {
		if c[i] != cur[i] {
			return c[i] > cur[i]
		}
	}
	return false
}
```

`internal/selfupdate/checker.go`:

```go
package selfupdate

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
	"time"
)

type Release struct {
	Tag         string `json:"tag"`
	Name        string `json:"name"`
	Notes       string `json:"notes"`
	URL         string `json:"url"`
	PublishedAt string `json:"publishedAt"`
}

// Status ist das, was die Seite „System" anzeigt.
type Status struct {
	Current   string   `json:"current"`
	Latest    *Release `json:"latest"`
	Newer     bool     `json:"newer"`
	CheckedAt string   `json:"checkedAt,omitempty"`
	Error     string   `json:"error,omitempty"`
	Enabled   bool     `json:"enabled"`           // Host-Watcher eingerichtet
	Pending   string   `json:"pending,omitempty"` // angeforderter Tag
}

type Checker struct {
	Repo    string
	Token   string
	Current string
	APIBase string
	HTTP    *http.Client
	Now     func() time.Time

	mu        sync.Mutex
	latest    *Release
	checkedAt time.Time
	lastErr   string
}

func NewChecker(repo, token, current string) *Checker {
	return &Checker{
		Repo: repo, Token: token, Current: current,
		APIBase: "https://api.github.com",
		HTTP:    &http.Client{Timeout: 30 * time.Second},
		Now:     time.Now,
	}
}

type ghRelease struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name"`
	Body        string `json:"body"`
	HTMLURL     string `json:"html_url"`
	PublishedAt string `json:"published_at"`
	Draft       bool   `json:"draft"`
	Prerelease  bool   `json:"prerelease"`
}

// Check fragt die Releases ab und merkt sich das neueste stabile.
func (c *Checker) Check(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("%s/repos/%s/releases?per_page=30", c.APIBase, c.Repo), nil)
	if err != nil {
		return c.fail(err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "pistonary-selfupdate")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return c.fail(fmt.Errorf("GitHub nicht erreichbar: %w", err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return c.fail(fmt.Errorf("GitHub antwortet mit %s", resp.Status))
	}
	var raw []ghRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&raw); err != nil {
		return c.fail(fmt.Errorf("GitHub-Antwort unlesbar: %w", err))
	}
	var best *Release
	for _, r := range raw {
		if r.Draft || r.Prerelease || !ValidTag(r.TagName) {
			continue
		}
		if best == nil || Newer(r.TagName, best.Tag) {
			best = &Release{Tag: r.TagName, Name: r.Name, Notes: r.Body, URL: r.HTMLURL, PublishedAt: r.PublishedAt}
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.latest, c.checkedAt, c.lastErr = best, c.Now(), ""
	return nil
}

func (c *Checker) fail(err error) error {
	c.mu.Lock()
	c.lastErr = err.Error()
	c.mu.Unlock()
	return err
}

func (c *Checker) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := Status{Current: c.Current, Latest: c.latest, Error: c.lastErr}
	if c.latest != nil {
		s.Newer = Newer(c.latest.Tag, c.Current)
	}
	if !c.checkedAt.IsZero() {
		s.CheckedAt = c.checkedAt.UTC().Format(time.RFC3339)
	}
	return s
}

// Run prüft sofort und dann in festem Abstand, bis ctx endet.
func (c *Checker) Run(ctx context.Context, every time.Duration) {
	for {
		if err := c.Check(ctx); err != nil && ctx.Err() == nil {
			log.Printf("Update-Prüfung: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}
```

- [ ] **Step 4: Tests laufen lassen**

Run: `go test ./internal/selfupdate/`
Expected: `ok`

- [ ] **Step 5: Commit**

```powershell
git add internal/selfupdate
git commit -m "feat(selfupdate): Semver-Vergleich und Release-Check über GitHub"
```

---

### Task 4: Update anstoßen, System-API, Konfiguration und Wiring

**Files:**
- Create: `internal/selfupdate/updater.go`, `internal/selfupdate/updater_test.go`, `internal/system/handler.go`
- Modify: `internal/config/config.go`, `internal/config/config_test.go`, `internal/server/server.go`, `internal/server/server_test.go`, `cmd/pistonary/main.go`

**Interfaces:**
- Consumes: `selfupdate.Checker`/`Status`/`ValidTag` (Task 3), `(*storage.DB).BackupTo` (Task 2), `(*auth.Handler).Require`/`RequireAdmin` (Task 1), `apperr.Invalid`
- Produces:
  - `selfupdate.Updater{Checker *Checker; SignalDir string; Backup func(name string) error; Now func() time.Time}`, `(*Updater).Enabled() bool`, `(*Updater).Status() Status`, `(*Updater).Apply(tag string) error`, `selfupdate.ErrNotConfigured`
  - Config: `UpdateRepo` (`PISTONARY_UPDATE_REPO`, Default `TigerKnight555/Pistonary`), `GitHubToken` (`PISTONARY_GITHUB_TOKEN`), `SignalDir` (`PISTONARY_SIGNAL_DIR`, Default leer), `UpdateAPI` (`PISTONARY_UPDATE_API`, Default `https://api.github.com`, nur für Tests)
  - `server.Deps` + Felder `Version string`, `Updater *selfupdate.Updater` (nil = keine Update-Routen außer Version)
  - Endpunkte: `GET /api/system/version` (Login) → `{"version": "..."}`; `GET /api/system/update` (Admin) → Status; `POST /api/system/update/check` (Admin) → Status (200 auch bei GitHub-Fehler, Fehler steht in `error`); `POST /api/system/update` (Admin) Body `{"tag":"vX.Y.Z"}` → 202 + Status; 409 wenn nicht eingerichtet; 400 wenn Tag nicht angeboten

- [ ] **Step 1: Failing Test für den Updater** – `internal/selfupdate/updater_test.go`

```go
package selfupdate

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

func newTestUpdater(t *testing.T, current string) (*Updater, *[]string) {
	c := newTestChecker(fakeGitHub(t, 200, releasesJSON), current)
	if err := c.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	var backups []string
	u := &Updater{
		Checker:   c,
		SignalDir: t.TempDir(),
		Backup:    func(name string) error { backups = append(backups, name); return nil },
		Now:       func() time.Time { return time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC) },
	}
	return u, &backups
}

func TestApplyWritesSignalAfterBackup(t *testing.T) {
	u, backups := newTestUpdater(t, "v2.0.0")
	if !u.Enabled() {
		t.Fatal("beschreibbarer Signal-Ordner gilt nicht als eingerichtet")
	}
	if err := u.Apply("v2.1.0"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(u.SignalDir, "selfupdate.request"))
	if err != nil || string(b) != "v2.1.0\n" {
		t.Fatalf("Signaldatei: %q, %v", b, err)
	}
	if len(*backups) != 1 || (*backups)[0] != "pre-update-v2.0.0-v2.1.0-20261205-080000.db" {
		t.Fatalf("Backups: %v", *backups)
	}
	if s := u.Status(); s.Pending != "v2.1.0" || !s.Enabled {
		t.Fatalf("Status: %+v", s)
	}
}

func TestApplyRejectsTagsNotOffered(t *testing.T) {
	u, backups := newTestUpdater(t, "v2.0.0")
	for _, tag := range []string{"v2.0.0", "v3.0.0", "v2.2.0-rc1", "v1-legacy", "v2.1.0;reboot"} {
		var ve apperr.ValidationError
		if err := u.Apply(tag); !errors.As(err, &ve) {
			t.Errorf("%q: erwartet ValidationError, bekommen %v", tag, err)
		}
	}
	if len(*backups) != 0 {
		t.Fatalf("Backup trotz Ablehnung: %v", *backups)
	}
	if _, err := os.Stat(filepath.Join(u.SignalDir, "selfupdate.request")); !os.IsNotExist(err) {
		t.Fatal("Signaldatei trotz Ablehnung geschrieben")
	}
}

func TestApplyNotConfigured(t *testing.T) {
	u, _ := newTestUpdater(t, "v2.0.0")
	u.SignalDir = ""
	if u.Enabled() || !errors.Is(u.Apply("v2.1.0"), ErrNotConfigured) {
		t.Fatal("ohne Signal-Ordner muss ErrNotConfigured kommen")
	}
}

func TestApplyStopsWhenBackupFails(t *testing.T) {
	u, _ := newTestUpdater(t, "v2.0.0")
	u.Backup = func(string) error { return errors.New("Platte voll") }
	if err := u.Apply("v2.1.0"); err == nil {
		t.Fatal("Fehler erwartet")
	}
	if _, err := os.Stat(filepath.Join(u.SignalDir, "selfupdate.request")); !os.IsNotExist(err) {
		t.Fatal("Signaldatei trotz fehlgeschlagenem Backup")
	}
}
```

- [ ] **Step 2: Test laufen lassen**

Run: `go test ./internal/selfupdate/`
Expected: FAIL, `undefined: Updater`

- [ ] **Step 3: Implementierung** – `internal/selfupdate/updater.go`

```go
package selfupdate

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

const signalFile = "selfupdate.request"

var ErrNotConfigured = errors.New("Selbst-Update ist auf diesem Server nicht eingerichtet (Host-Watcher fehlt, siehe README).")

// Updater stößt ein Update an: erst Datenbank-Backup, dann Signaldatei für
// den Host-Watcher. Der Container selbst baut und startet nichts.
type Updater struct {
	Checker   *Checker
	SignalDir string                  // leer = nicht eingerichtet
	Backup    func(name string) error // legt eine Datenbank-Sicherung unter diesem Dateinamen an
	Now       func() time.Time

	mu      sync.Mutex
	pending string
}

// Enabled: Signal-Ordner gesetzt und für den Container beschreibbar.
func (u *Updater) Enabled() bool {
	if u.SignalDir == "" {
		return false
	}
	f, err := os.CreateTemp(u.SignalDir, ".probe-*")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	os.Remove(name)
	return true
}

func (u *Updater) Status() Status {
	s := u.Checker.Status()
	s.Enabled = u.Enabled()
	u.mu.Lock()
	s.Pending = u.pending
	u.mu.Unlock()
	return s
}

var unsafeChars = regexp.MustCompile(`[^A-Za-z0-9._-]`)

// Apply akzeptiert nur das angebotene neuere Release, sichert die Datenbank
// und schreibt dann die Signaldatei (atomar per Umbenennen).
func (u *Updater) Apply(tag string) error {
	if !u.Enabled() {
		return ErrNotConfigured
	}
	s := u.Checker.Status()
	if !ValidTag(tag) || s.Latest == nil || s.Latest.Tag != tag || !s.Newer {
		return apperr.Invalid("Diese Version wird nicht als Update angeboten.")
	}
	name := fmt.Sprintf("pre-update-%s-%s-%s.db",
		unsafeChars.ReplaceAllString(s.Current, "_"), tag, u.Now().UTC().Format("20060102-150405"))
	if err := u.Backup(name); err != nil {
		return fmt.Errorf("Sicherung vor dem Update fehlgeschlagen: %w", err)
	}
	tmp := filepath.Join(u.SignalDir, signalFile+".tmp")
	if err := os.WriteFile(tmp, []byte(tag+"\n"), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, filepath.Join(u.SignalDir, signalFile)); err != nil {
		return err
	}
	u.mu.Lock()
	u.pending = tag
	u.mu.Unlock()
	return nil
}
```

- [ ] **Step 4: Updater-Tests laufen lassen**

Run: `go test ./internal/selfupdate/`
Expected: `ok`

- [ ] **Step 5: Konfiguration** – Test an `internal/config/config_test.go` anhängen

```go
func TestFromEnvUpdateSettings(t *testing.T) {
	c := FromEnv(func(string) string { return "" })
	if c.UpdateRepo != "TigerKnight555/Pistonary" || c.UpdateAPI != "https://api.github.com" || c.SignalDir != "" || c.GitHubToken != "" {
		t.Fatalf("Defaults: %+v", c)
	}
	env := map[string]string{
		"PISTONARY_UPDATE_REPO":  "me/fork",
		"PISTONARY_UPDATE_API":   "http://localhost:9999",
		"PISTONARY_SIGNAL_DIR":   "/signal",
		"PISTONARY_GITHUB_TOKEN": "t",
	}
	c = FromEnv(func(k string) string { return env[k] })
	if c.UpdateRepo != "me/fork" || c.UpdateAPI != "http://localhost:9999" || c.SignalDir != "/signal" || c.GitHubToken != "t" {
		t.Fatalf("Overrides: %+v", c)
	}
}
```

`internal/config/config.go`: Felder ergänzen
```go
	UpdateRepo  string // GitHub-Repo für den Release-Check ("owner/name")
	GitHubToken string // optional, nur für private Repos oder Rate-Limits
	SignalDir   string // Ordner für die Signaldatei an den Host-Watcher; leer = Selbst-Update aus
	UpdateAPI   string // GitHub-API-Basis (nur für Tests überschreiben)
```
und in `FromEnv` nach dem Struct-Literal (Default `UpdateRepo: "TigerKnight555/Pistonary", UpdateAPI: "https://api.github.com"` ins Literal aufnehmen):
```go
	if v := get("PISTONARY_UPDATE_REPO"); v != "" {
		c.UpdateRepo = v
	}
	if v := get("PISTONARY_UPDATE_API"); v != "" {
		c.UpdateAPI = v
	}
	c.SignalDir = get("PISTONARY_SIGNAL_DIR")
	c.GitHubToken = get("PISTONARY_GITHUB_TOKEN")
```

Run: `go test ./internal/config/` → `ok`

- [ ] **Step 6: Failing Integrationstest** – an `internal/server/server_test.go` anhängen (Imports `context`, `net/http/httptest`, `os`, `path/filepath`, `selfupdate` ergänzen)

```go
func newUpdateServer(t *testing.T) (http.Handler, string) {
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"tag_name":"v2.1.0","name":"2.1","body":"Neu","html_url":"u","published_at":"2026-12-02T10:00:00Z"}]`))
	}))
	t.Cleanup(gh.Close)
	db := storagetest.Open(t)
	checker := selfupdate.NewChecker("owner/repo", "", "v2.0.0")
	checker.APIBase = gh.URL
	signalDir := t.TempDir()
	dataDir := t.TempDir()
	updater := &selfupdate.Updater{
		Checker:   checker,
		SignalDir: signalDir,
		Backup:    func(name string) error { return db.BackupTo(filepath.Join(dataDir, "backups", name)) },
		Now:       time.Now,
	}
	h := New(Deps{DB: db, Config: config.Config{AllowSignup: true}, Version: "v2.0.0", Updater: updater})
	return h, signalDir
}

func TestSystemUpdateFlow(t *testing.T) {
	h, signalDir := newUpdateServer(t)
	admin := register(t, h, "a@example.org")
	user := register(t, h, "b@example.org")

	if rec := httpxtest.Call(t, h, "GET", "/api/system/version", nil, user); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"version":"v2.0.0"`) {
		t.Fatalf("version: %d %s", rec.Code, rec.Body)
	}
	if rec := httpxtest.Call(t, h, "GET", "/api/system/update", nil, user); rec.Code != http.StatusForbidden {
		t.Fatalf("Nicht-Admin sieht Update: %d", rec.Code)
	}
	chk := httpxtest.Call(t, h, "POST", "/api/system/update/check", nil, admin)
	if chk.Code != 200 || !strings.Contains(chk.Body.String(), `"newer":true`) || !strings.Contains(chk.Body.String(), `"enabled":true`) {
		t.Fatalf("check: %d %s", chk.Code, chk.Body)
	}
	if rec := httpxtest.Call(t, h, "POST", "/api/system/update", map[string]string{"tag": "v9.9.9"}, admin); rec.Code != 400 {
		t.Fatalf("nicht angebotener Tag: %d", rec.Code)
	}
	if rec := httpxtest.Call(t, h, "POST", "/api/system/update", map[string]string{"tag": "v2.1.0"}, user); rec.Code != http.StatusForbidden {
		t.Fatalf("Nicht-Admin darf updaten: %d", rec.Code)
	}
	upd := httpxtest.Call(t, h, "POST", "/api/system/update", map[string]string{"tag": "v2.1.0"}, admin)
	if upd.Code != http.StatusAccepted || !strings.Contains(upd.Body.String(), `"pending":"v2.1.0"`) {
		t.Fatalf("update: %d %s", upd.Code, upd.Body)
	}
	if b, _ := os.ReadFile(filepath.Join(signalDir, "selfupdate.request")); string(b) != "v2.1.0\n" {
		t.Fatalf("Signaldatei: %q", b)
	}
}

func TestSystemUpdateNotConfigured(t *testing.T) {
	db := storagetest.Open(t)
	checker := selfupdate.NewChecker("owner/repo", "", "v2.0.0")
	h2 := New(Deps{DB: db, Config: config.Config{AllowSignup: true}, Version: "v2.0.0",
		Updater: &selfupdate.Updater{Checker: checker, Backup: func(string) error { return nil }, Now: time.Now}})
	admin := register(t, h2, "a@example.org")
	rec := httpxtest.Call(t, h2, "POST", "/api/system/update", map[string]string{"tag": "v2.1.0"}, admin)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "nicht eingerichtet") {
		t.Fatalf("ohne Signal-Ordner: %d %s", rec.Code, rec.Body)
	}
}
```

Zusätzliche Imports in `server_test.go`: `net/http/httptest`, `os`, `path/filepath`, `time`, `github.com/TigerKnight555/Pistonary/internal/selfupdate`.

- [ ] **Step 7: Test laufen lassen**

Run: `go test ./internal/server/`
Expected: FAIL, `unknown field Version in struct literal of type Deps`

- [ ] **Step 8: System-Handler** – `internal/system/handler.go`

```go
// Package system stellt Version und Selbst-Update über HTTP bereit.
package system

import (
	"errors"
	"net/http"

	"github.com/TigerKnight555/Pistonary/internal/httpx"
	"github.com/TigerKnight555/Pistonary/internal/selfupdate"
)

type Handler struct {
	Version string
	Updater *selfupdate.Updater // nil = nur Versionsanzeige
}

func (h *Handler) Routes(mux *http.ServeMux, require, requireAdmin func(http.Handler) http.Handler) {
	mux.Handle("GET /api/system/version", require(http.HandlerFunc(h.version)))
	if h.Updater == nil {
		return
	}
	mux.Handle("GET /api/system/update", requireAdmin(http.HandlerFunc(h.status)))
	mux.Handle("POST /api/system/update/check", requireAdmin(http.HandlerFunc(h.check)))
	mux.Handle("POST /api/system/update", requireAdmin(http.HandlerFunc(h.apply)))
}

func (h *Handler) version(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"version": h.Version})
}

func (h *Handler) status(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, h.Updater.Status())
}

// check: ein GitHub-Fehler ist kein Fehler der Anfrage; er steht im Status.
func (h *Handler) check(w http.ResponseWriter, r *http.Request) {
	_ = h.Updater.Checker.Check(r.Context())
	httpx.WriteJSON(w, http.StatusOK, h.Updater.Status())
}

func (h *Handler) apply(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Tag string `json:"tag"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	err := h.Updater.Apply(body.Tag)
	if errors.Is(err, selfupdate.ErrNotConfigured) {
		httpx.WriteError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, h.Updater.Status())
}
```

- [ ] **Step 9: Wiring** – `internal/server/server.go`

`Deps` ergänzen:
```go
	Version string              // laufende Version (ldflags)
	Updater *selfupdate.Updater // nil = kein Selbst-Update
```
und nach der `cars`-Registrierung:
```go
	(&system.Handler{Version: d.Version, Updater: d.Updater}).Routes(mux, authH.Require, authH.RequireAdmin)
```
(Imports `internal/selfupdate` und `internal/system` ergänzen.)

`cmd/pistonary/main.go` in `run()` nach `PruneSessions` und vor `srv := ...`:
```go
	checker := selfupdate.NewChecker(cfg.UpdateRepo, cfg.GitHubToken, version)
	checker.APIBase = cfg.UpdateAPI
	updater := &selfupdate.Updater{
		Checker:   checker,
		SignalDir: cfg.SignalDir,
		Backup: func(name string) error {
			return db.BackupTo(filepath.Join(cfg.DataDir, "backups", name))
		},
		Now: time.Now,
	}
	go checker.Run(ctx, 6*time.Hour)
```
und im `server.New`-Aufruf `Version: version, Updater: updater` ergänzen. Import `internal/selfupdate` ergänzen.

- [ ] **Step 10: Tests und Build**

Run: `gofmt -l .; go vet ./...; go test ./...`
Expected: keine gofmt-Ausgabe, alle Pakete `ok`.

- [ ] **Step 11: Commit**

```powershell
git add internal cmd
git commit -m "feat: Selbst-Update anstoßen (Backup + Signaldatei), System-API nur für Admins"
```

---

### Task 5: Oberfläche „System"

**Files:**
- Create: `web/src/lib/update.js`, `web/src/lib/update.test.js`, `web/src/views/System.svelte`
- Modify: `web/src/lib/icons.js`, `web/src/components/Layout.svelte`, `web/src/App.svelte`

**Interfaces:**
- Consumes: `/api/system/version`, `/api/system/update`, `/api/system/update/check`, `POST /api/system/update` (Task 4); `user.isAdmin` aus `/api/auth/me`
- Produces: `waitForVersion(getVersion, oldVersion, opts) → Promise<string>`; Route `#/system` (nur Admins); `ICON.settings`

- [ ] **Step 1: Failing Test** – `web/src/lib/update.test.js`

```js
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { waitForVersion } from './update.js';

function fakeClock() {
  let t = 0;
  return { now: () => t, sleep: async ms => { t += ms; } };
}

test('wartet über Neustart-Fehler hinweg auf die neue Version', async () => {
  const answers = ['v2.0.0', new Error('Server nicht erreichbar.'), new Error('x'), 'v2.1.0'];
  const get = async () => {
    const a = answers.shift();
    if (a instanceof Error) throw a;
    return a;
  };
  const v = await waitForVersion(get, 'v2.0.0', { interval: 3000, timeout: 600000, ...fakeClock() });
  assert.equal(v, 'v2.1.0');
});

test('gibt nach dem Timeout mit Hinweis auf das Protokoll auf', async () => {
  await assert.rejects(
    waitForVersion(async () => 'v2.0.0', 'v2.0.0', { interval: 3000, timeout: 9000, ...fakeClock() }),
    /pistonary-selfupdate\.log/,
  );
});
```

- [ ] **Step 2: Test laufen lassen**

Run: `cd web; npm test; cd ..`
Expected: FAIL, `Cannot find module ... update.js`

- [ ] **Step 3: Implementierung** – `web/src/lib/update.js`

```js
// Nach einem angestoßenen Update warten, bis der Server mit einer anderen
// Version antwortet. Während Build und Neustart schlagen Anfragen fehl – erwartet.
export async function waitForVersion(getVersion, oldVersion, {
  interval = 3000,
  timeout = 600000,
  sleep = ms => new Promise(resolve => setTimeout(resolve, ms)),
  now = () => Date.now(),
} = {}) {
  const end = now() + timeout;
  while (now() < end) {
    await sleep(interval);
    try {
      const v = await getVersion();
      if (v && v !== oldVersion) return v;
    } catch {
      // Server startet gerade neu
    }
  }
  throw new Error('Das Update dauert ungewöhnlich lange. Bitte das Protokoll auf dem Server prüfen (/var/log/pistonary-selfupdate.log).');
}
```

Run: `cd web; npm test; cd ..` → alle `ok`

- [ ] **Step 4: Icon** – in `web/src/lib/icons.js` dem Objekt `ICON` hinzufügen (SVG aus `ICON.settings` des Prototyps):

```js
  settings: '<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-2.8 1.2V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-2.8-1.2l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1A1.7 1.7 0 0 0 3.1 14H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.2-2.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1A1.7 1.7 0 0 0 10 3.1V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 2.8 1.2l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0 1.2 2.8H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1.1z"/></svg>',
```

- [ ] **Step 5: Seite** – `web/src/views/System.svelte`

```svelte
<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { waitForVersion } from '../lib/update.js';
  import PageHead from '../components/PageHead.svelte';

  let s = $state(null);
  let error = $state('');
  let busy = $state(false);
  let updating = $state('');

  const fdate = iso => (iso ? new Date(iso).toLocaleString('de-DE') : '–');

  onMount(async () => {
    try {
      s = await api.get('/api/system/update');
    } catch (e) {
      error = e.message;
    }
  });

  async function check() {
    busy = true;
    error = '';
    try {
      s = await api.post('/api/system/update/check');
    } catch (e) {
      error = e.message;
    } finally {
      busy = false;
    }
  }

  async function update() {
    const tag = s.latest.tag;
    if (!confirm(`Pistonary auf ${tag} aktualisieren?\nVorher wird die Datenbank gesichert. Während des Neustarts ist Pistonary kurz nicht erreichbar.`)) return;
    busy = true;
    error = '';
    try {
      await api.post('/api/system/update', { tag });
      updating = tag;
      await waitForVersion(async () => (await api.get('/api/system/version')).version, s.current);
      location.reload();
    } catch (e) {
      error = e.message;
      updating = '';
    } finally {
      busy = false;
    }
  }
</script>

<PageHead title="System" sub="Version und Updates" />
{#if error}<div class="errline">{error}</div>{/if}

{#if s}
  <section class="card">
    <header><h2>Version</h2></header>
    <dl class="kv" style="max-width:420px">
      <dt>Installiert</dt><dd>{s.current}</dd>
      <dt>Neueste Version</dt><dd>{s.latest ? s.latest.tag : '–'}</dd>
      <dt>Zuletzt geprüft</dt><dd>{fdate(s.checkedAt)}</dd>
    </dl>
    {#if s.error}<p class="errline">Prüfung fehlgeschlagen: {s.error}</p>{/if}

    {#if updating}
      <div class="banner">Update auf {updating} läuft. Pistonary wird neu gebaut und startet gleich neu; die Seite lädt dann von selbst.</div>
    {:else if s.newer}
      <p><strong>Version {s.latest.tag} ist verfügbar.</strong></p>
      {#if !s.enabled}
        <p class="small muted">Selbst-Update ist auf diesem Server nicht eingerichtet. Host-Watcher installieren: siehe README, Abschnitt „Update per Knopf".</p>
      {/if}
    {:else if s.latest}
      <p class="muted">Pistonary ist aktuell.</p>
    {/if}

    <div class="row">
      <button class="btn" type="button" onclick={check} disabled={busy || !!updating}>Jetzt prüfen</button>
      {#if s.newer && !updating}
        <button class="btn primary" type="button" onclick={update} disabled={busy || !s.enabled}>Auf {s.latest.tag} aktualisieren</button>
      {/if}
    </div>
  </section>

  {#if s.newer && s.latest.notes}
    <section class="card">
      <header><h2>Neu in {s.latest.tag}</h2>{#if s.latest.url}<a class="small" href={s.latest.url} target="_blank" rel="noopener noreferrer">auf GitHub</a>{/if}</header>
      <p style="white-space:pre-wrap;margin:0">{s.latest.notes}</p>
    </section>
  {/if}
{/if}
```

- [ ] **Step 6: Navigation und Route**

`web/src/components/Layout.svelte`: die Konstante `nav` ersetzen durch
```js
  const nav = $derived([
    { path: '/garage', label: 'Garage', icon: ICON.garage, also: ['/cars'] },
    ...(user.isAdmin ? [{ path: '/system', label: 'System', icon: ICON.settings, also: [] }] : []),
  ]);
```

`web/src/App.svelte`: Import `import System from './views/System.svelte';` ergänzen und den Layout-Inhalt ersetzen durch
```svelte
    {#if carMatch}
      {#key carMatch[1]}<CarForm id={carMatch[1]} />{/key}
    {:else if route.path === '/system' && user.isAdmin}
      <System />
    {:else}
      <Garage />
    {/if}
```

- [ ] **Step 7: Tests und Build**

Run: `cd web; npm test; npm run build; cd ..`
Expected: alle Tests `ok`, Build ohne Warnungen.

- [ ] **Step 8: Commit**

```powershell
git add web/src
git commit -m "feat(web): Seite System mit Versionsanzeige und Update per Knopf"
```

---

### Task 6: Host-Watcher und Compose

**Files:**
- Create: `deploy/host-watcher/pistonary-selfupdate-watcher.sh`, `deploy/host-watcher/install.sh`, `deploy/host-watcher/test-watcher.sh`
- Modify: `docker-compose.yml`, `.dockerignore`, `.gitignore`, `.gitattributes`

**Interfaces:**
- Consumes: Signaldatei-Format aus Task 4 (`<tag>\n` in `selfupdate.request`)
- Produces: systemd-Units `pistonary-selfupdate.path`/`.service`; Ordner `<repo>/host-signal` (UID 10001) gemountet nach `/signal`; Umgebungsvariablen des Skripts `PISTONARY_SIGNAL_FILE`, `PISTONARY_REPO_DIR`, optional `PISTONARY_UPDATE_LOG`, `PISTONARY_DOCKER` (für Tests)

- [ ] **Step 1: Watcher-Skript** – `deploy/host-watcher/pistonary-selfupdate-watcher.sh`

```sh
#!/bin/sh
# Pistonary Host-Watcher: aktualisiert Pistonary auf einen Release-Tag.
# Gestartet von systemd (pistonary-selfupdate.path), sobald der Container die
# Signaldatei schreibt. Schlägt der Build fehl, läuft der alte Container weiter
# und das Repo wird auf den vorherigen Stand zurückgesetzt.
set -u
SIGNAL_FILE="${PISTONARY_SIGNAL_FILE:?nicht gesetzt – kommt aus dem systemd-Unit}"
REPO_DIR="${PISTONARY_REPO_DIR:?nicht gesetzt – kommt aus dem systemd-Unit}"
LOG="${PISTONARY_UPDATE_LOG:-/var/log/pistonary-selfupdate.log}"
DOCKER="${PISTONARY_DOCKER:-docker}"

log() {
  logger -t pistonary-selfupdate "$*" 2>/dev/null
  echo "$(date '+%F %T') $*" >>"$LOG"
}

[ -f "$SIGNAL_FILE" ] || exit 0

if [ -z "$(find "$SIGNAL_FILE" -mmin -10 2>/dev/null)" ]; then
  rm -f "$SIGNAL_FILE"
  log "Veraltete Signaldatei verworfen"
  exit 0
fi

TAG=$(head -n1 "$SIGNAL_FILE" | tr -d '[:space:]')
rm -f "$SIGNAL_FILE"

if ! printf '%s' "$TAG" | grep -Eq '^v(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})$'; then
  log "Abgelehnt: ungültiger Tag '$TAG'"
  exit 1
fi

cd "$REPO_DIR" || { log "Repo-Ordner fehlt: $REPO_DIR"; exit 1; }

# git als Besitzer des Repos ausführen (Rechte und Zugangsdaten stimmen dann)
OWNER=$(stat -c '%U' .git)
as_owner() { runuser -u "$OWNER" -- "$@"; }

if ! as_owner timeout 600 git fetch --tags origin >>"$LOG" 2>&1; then
  log "git fetch fehlgeschlagen"
  exit 1
fi
if ! as_owner git rev-parse -q --verify "refs/tags/$TAG" >/dev/null; then
  log "Abgelehnt: Tag $TAG existiert nicht"
  exit 1
fi

PREV=$(as_owner git rev-parse HEAD)
if ! as_owner git checkout -q -f "$TAG" >>"$LOG" 2>&1; then
  log "git checkout $TAG fehlgeschlagen"
  exit 1
fi
log "Stand $TAG ausgecheckt (vorher $PREV), baue neu"

if PISTONARY_VERSION="$TAG" timeout 1800 $DOCKER compose up -d --build pistonary >>"$LOG" 2>&1; then
  log "Update auf $TAG abgeschlossen"
else
  log "Build oder Start von $TAG fehlgeschlagen – alter Container läuft weiter, Repo zurück auf $PREV"
  as_owner git checkout -q -f "$PREV" >>"$LOG" 2>&1
  exit 1
fi
```

- [ ] **Step 2: Installationsskript** – `deploy/host-watcher/install.sh`

```sh
#!/bin/sh
# Richtet den Host-Watcher für das Pistonary-Selbst-Update ein (einmalig).
# Aufruf im Repo-Ordner: sudo sh deploy/host-watcher/install.sh
set -eu
[ "$(id -u)" -eq 0 ] || { echo "Bitte mit sudo ausführen." >&2; exit 1; }

HERE=$(cd "$(dirname "$0")" && pwd)
REPO_DIR=$(cd "$HERE/../.." && pwd)
SIGNAL_DIR="$REPO_DIR/host-signal"

mkdir -p "$SIGNAL_DIR"
chown 10001:10001 "$SIGNAL_DIR" # Container-Benutzer aus dem Dockerfile darf schreiben
chmod 755 "$SIGNAL_DIR"

install -m 755 "$HERE/pistonary-selfupdate-watcher.sh" /usr/local/bin/pistonary-selfupdate-watcher.sh

cat >/etc/systemd/system/pistonary-selfupdate.path <<EOF
[Unit]
Description=Pistonary: wartet auf eine Update-Anforderung

[Path]
PathExists=$SIGNAL_DIR/selfupdate.request
Unit=pistonary-selfupdate.service

[Install]
WantedBy=multi-user.target
EOF

cat >/etc/systemd/system/pistonary-selfupdate.service <<EOF
[Unit]
Description=Pistonary: Selbst-Update ausführen

[Service]
Type=oneshot
Environment=PISTONARY_SIGNAL_FILE=$SIGNAL_DIR/selfupdate.request
Environment=PISTONARY_REPO_DIR=$REPO_DIR
ExecStart=/usr/local/bin/pistonary-selfupdate-watcher.sh
TimeoutStartSec=45min
EOF

systemctl daemon-reload
systemctl enable --now pistonary-selfupdate.path
systemctl is-active pistonary-selfupdate.path
echo "Host-Watcher eingerichtet. Signal-Ordner: $SIGNAL_DIR"
echo "Danach Pistonary neu starten: docker compose up -d"
```

- [ ] **Step 3: Skript-Test** – `deploy/host-watcher/test-watcher.sh`

```sh
#!/bin/sh
# Testet pistonary-selfupdate-watcher.sh mit einem Wegwerf-Repo und einem
# Docker-Ersatz. Als root ausführen (runuser), z. B. in WSL:
#   wsl -u root -- sh deploy/host-watcher/test-watcher.sh
set -eu
HERE=$(cd "$(dirname "$0")" && pwd)
WATCHER="$HERE/pistonary-selfupdate-watcher.sh"
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
FAILS=0
ok()   { echo "ok   $1"; }
fail() { echo "FAIL $1"; FAILS=$((FAILS + 1)); }

git init -q "$T/origin"
git -C "$T/origin" -c user.email=t@example.org -c user.name=T commit -q --allow-empty -m eins
git -C "$T/origin" tag v2.0.0
git -C "$T/origin" -c user.email=t@example.org -c user.name=T commit -q --allow-empty -m zwei
git -C "$T/origin" tag v2.0.1
git clone -q "$T/origin" "$T/repo"
git -C "$T/repo" checkout -q v2.0.0

# Docker-Ersatz: protokolliert Aufruf und Version, Exit-Code steuerbar
cat >"$T/docker" <<'EOF'
#!/bin/sh
echo "$PISTONARY_VERSION $*" >>"$DOCKER_CALLS"
exit "${DOCKER_EXIT:-0}"
EOF
chmod +x "$T/docker"

run() { # $1 = Inhalt der Signaldatei
  printf '%s\n' "$1" >"$T/selfupdate.request"
  PISTONARY_SIGNAL_FILE="$T/selfupdate.request" PISTONARY_REPO_DIR="$T/repo" \
    PISTONARY_UPDATE_LOG="$T/log" PISTONARY_DOCKER="$T/docker" DOCKER_CALLS="$T/calls" \
    DOCKER_EXIT="${DOCKER_EXIT:-0}" sh "$WATCHER" || true
}
head_tag() { git -C "$T/repo" describe --tags --exact-match 2>/dev/null || echo none; }

: >"$T/calls"
run 'v2.0.0;reboot'
[ ! -s "$T/calls" ] && [ "$(head_tag)" = v2.0.0 ] && ok "ungültiger Tag abgelehnt" || fail "ungültiger Tag abgelehnt"

run 'v9.9.9'
[ ! -s "$T/calls" ] && [ "$(head_tag)" = v2.0.0 ] && ok "unbekannter Tag abgelehnt" || fail "unbekannter Tag abgelehnt"

printf 'v2.0.1\n' >"$T/selfupdate.request"
touch -d '20 minutes ago' "$T/selfupdate.request"
PISTONARY_SIGNAL_FILE="$T/selfupdate.request" PISTONARY_REPO_DIR="$T/repo" PISTONARY_UPDATE_LOG="$T/log" \
  PISTONARY_DOCKER="$T/docker" DOCKER_CALLS="$T/calls" sh "$WATCHER" || true
[ ! -e "$T/selfupdate.request" ] && [ ! -s "$T/calls" ] && ok "veraltete Signaldatei verworfen" || fail "veraltete Signaldatei verworfen"

DOCKER_EXIT=1 run 'v2.0.1'
[ "$(head_tag)" = v2.0.0 ] && grep -q '^v2.0.1 compose up -d --build pistonary$' "$T/calls" \
  && ok "fehlgeschlagener Build setzt Repo zurück" || fail "fehlgeschlagener Build setzt Repo zurück"

: >"$T/calls"
run 'v2.0.1'
[ "$(head_tag)" = v2.0.1 ] && grep -q '^v2.0.1 compose up -d --build pistonary$' "$T/calls" && [ ! -e "$T/selfupdate.request" ] \
  && ok "gültiges Update ausgecheckt und gebaut" || fail "gültiges Update ausgecheckt und gebaut"

[ "$FAILS" -eq 0 ] && echo "Alle Tests bestanden." || { echo "$FAILS Test(s) fehlgeschlagen"; cat "$T/log"; exit 1; }
```

- [ ] **Step 4: Skript-Test ausführen** (in WSL als root, aus PowerShell)

```powershell
wsl -u root -- sh -c "cd /mnt/c/Entwicklung/GIT/Pistonary && sh deploy/host-watcher/test-watcher.sh"
```
Expected: fünf Zeilen `ok …`, dann `Alle Tests bestanden.`

- [ ] **Step 5: Compose und Ignore-Dateien**

`docker-compose.yml` im Service `pistonary`:
```yaml
    volumes:
      - pistonary-data:/data
      # Signal-Ordner für das Selbst-Update, angelegt von deploy/host-watcher/install.sh
      - ./host-signal:/signal
    environment:
      PISTONARY_ALLOW_SIGNUP: "${PISTONARY_ALLOW_SIGNUP:-true}"
      PISTONARY_SECURE_COOKIES: "${PISTONARY_SECURE_COOKIES:-false}"
      PISTONARY_SIGNAL_DIR: /signal
      GOMEMLIMIT: "100MiB"
```
(bestehende Einträge behalten, nur die beiden neuen Zeilen ergänzen)

`.gitignore` und `.dockerignore`: Zeile `host-signal` bzw. `/host-signal/` ergänzen.
`.gitattributes`: Zeile `*.sh text eol=lf` ergänzen (Skripte laufen auf Linux).

- [ ] **Step 6: Commit**

```powershell
git add deploy docker-compose.yml .gitignore .dockerignore .gitattributes
git commit -m "feat(deploy): Host-Watcher für Selbst-Update mit Installations- und Testskript"
```

---

### Task 7: Doku, Release-Prozess und Abnahme

**Files:**
- Modify: `README.md`, `docs/specs/2026-11-28-remake-architektur.md`

- [ ] **Step 1: README** – nach „Update" (bestehender Abschnitt mit `git pull`) einfügen:

````markdown
### Update per Knopf

Pistonary kann sich selbst aktualisieren: Unter **System** (nur für Admins; Admin ist der zuerst
registrierte Benutzer) steht die installierte und die neueste Version mit den Release-Notizen. Ein
Klick auf „Aktualisieren" sichert die Datenbank (`/data/backups`) und beauftragt einen kleinen
Host-Dienst, den Release-Stand auszuchecken und den Container neu zu bauen.

Einmalig einrichten (im Repo-Ordner auf dem Server):

```bash
sudo sh deploy/host-watcher/install.sh
docker compose up -d
```

Protokoll: `/var/log/pistonary-selfupdate.log` bzw. `journalctl -t pistonary-selfupdate`.
Schlägt ein Build fehl, läuft die bisherige Version weiter.
````

und am Ende vor „Lizenz":

````markdown
## Release (Entwicklung)

1. `release/vX.Y.Z` von `develop` abzweigen, nach `main` mergen, zurück nach `develop` mergen.
2. Tag setzen und pushen: `git tag vX.Y.Z && git push origin main vX.Y.Z`
3. GitHub-Release anlegen: `gh release create vX.Y.Z --title "vX.Y.Z" --notes "…"`

Erst das GitHub-Release macht das Update in Pistonary sichtbar. Nur Tags der Form `vX.Y.Z` zählen.
````

- [ ] **Step 2: Spec angleichen** – in `docs/specs/2026-11-28-remake-architektur.md`, Abschnitt „Selbst-Update", Absatz **Admin-Rolle**: den Satz „Weitere Admins kann ein Admin ernennen." ersetzen durch „Weitere Admins ernennen kommt mit der Benutzerverwaltung (Phase 10)." und in der Roadmap-Zeile Phase 10 „Benutzerverwaltung (Admins ernennen, Registrierung freigeben)" ergänzen.

- [ ] **Step 3: Gesamtprüfung**

```powershell
gofmt -l .
go vet ./...
go test ./...
cd web; npm test; npm run build; cd ..
```
Expected: alles grün, keine Build-Warnungen.

- [ ] **Step 4: Ende-zu-Ende-Test in WSL** (Docker in WSL, als root für den Watcher)

Ziel: echter Container, echter Watcher, echtes `git checkout` + Rebuild – nur GitHub wird durch eine lokale Datei ersetzt.

1. Wegwerf-Klon: `wsl -u root -- sh -c "rm -rf /root/pistonary-e2e && git clone -q /mnt/c/Entwicklung/GIT/Pistonary /root/pistonary-e2e && cd /root/pistonary-e2e && git checkout -q feature/remake && git tag v2.0.0 && git -c user.email=t@example.org -c user.name=T commit -q --allow-empty -m e2e && git tag v2.0.1 && git checkout -q v2.0.0"` (Tags nur lokal im Klon; `git fetch --tags origin` holt aus dem Windows-Repo und löscht lokale Tags nicht).
2. Fake-Releases: im Klon `releases-e2e/repos/TigerKnight555/Pistonary/releases` als Datei mit Inhalt `[{"tag_name":"v2.0.1","name":"E2E","body":"Testrelease","html_url":"","published_at":"2026-12-01T00:00:00Z"}]` anlegen und mit `python3 -m http.server 8765 --directory releases-e2e` im Hintergrund ausliefern.
3. Compose-Override `docker-compose.override.yml` im Klon (nur dort, nicht committen):
   ```yaml
   services:
     pistonary:
       container_name: pistonary-e2e
       ports: ["3101:8080"]
       environment:
         PISTONARY_UPDATE_API: http://host.docker.internal:8765
       extra_hosts: ["host.docker.internal:host-gateway"]
   ```
4. `sh deploy/host-watcher/install.sh` im Klon (richtet Units für den Klon ein), dann `PISTONARY_VERSION=v2.0.0 docker compose up -d --build`.
5. Per `curl` (Cookie-Datei): Admin registrieren, `POST /api/system/update/check` → `"newer":true`, `"enabled":true`; `POST /api/system/update {"tag":"v2.0.1"}` → 202.
6. Bis zu 5 Minuten `GET /api/system/version` abfragen → `"version":"v2.0.1"`; `git -C /root/pistonary-e2e describe --tags` → `v2.0.1`; Backup-Datei unter `/data/backups` im Container vorhanden (`docker compose exec pistonary ls /data/backups`); Login-Cookie gilt weiter.
7. Aufräumen: `docker compose down -v`, `systemctl disable --now pistonary-selfupdate.path`, Units und `/usr/local/bin/pistonary-selfupdate-watcher.sh` entfernen, `systemctl daemon-reload`, HTTP-Server beenden, `/root/pistonary-e2e` löschen. Andere Container in WSL nicht anfassen.

Expected: Schritt 5 und 6 wie beschrieben; Protokoll `/var/log/pistonary-selfupdate.log` zeigt „Update auf v2.0.1 abgeschlossen".

- [ ] **Step 5: Commit**

```powershell
git add README.md docs/specs/2026-11-28-remake-architektur.md
git commit -m "docs: Update per Knopf, Release-Prozess"
```
