# Pistonary Remake – Phase 1 „Fundament" Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Lauffähiges Pistonary v2-Grundgerüst: Go-Backend mit SQLite, Login/Registrierung, Fahrzeuge anlegen/bearbeiten/löschen, Svelte-Oberfläche im Stil des Prototyps, als ein Docker-Container.

**Architecture:** Ein Go-Binary (`cmd/pistonary`) liefert JSON-API unter `/api/*` und die per `go:embed` eingebettete Svelte-SPA aus. SQLite (reines Go, `modernc.org/sqlite`) mit versionierten SQL-Migrationen. Ein Paket je Fachbereich (`auth`, `cars`, …) mit Store (SQL) und Handler (HTTP). Gesamtbild und spätere Phasen: `docs/specs/2026-11-28-remake-architektur.md`.

**Tech Stack:** Go 1.26 (net/http, database/sql), modernc.org/sqlite, golang.org/x/crypto/bcrypt, Svelte 5, Vite 6, @fontsource, Node 22 (nur Build), Docker (Alpine).

## Global Constraints

- Go-Modul: `github.com/TigerKnight555/Pistonary`
- Keine CGO-Abhängigkeiten (`CGO_ENABLED=0` muss bauen).
- Keine weiteren Go-Abhängigkeiten außer `modernc.org/sqlite` und `golang.org/x/crypto`.
- Geld in Cent (INTEGER), Kilometer als REAL in km, Datum als `YYYY-MM-DD`-TEXT.
- API-JSON-Felder in camelCase; Fehlerantworten immer `{"error": "<deutscher Text>"}`.
- Schreibende Requests (POST/PUT/PATCH/DELETE) nur mit `Content-Type: application/json` (CSRF-Schutz).
- Fremde Fahrzeuge antworten mit 404, nicht 403 (keine Existenz-Auskunft).
- Alle Texte in der Oberfläche auf Deutsch, Stil und CSS aus `prototype/pistonary.html`.
- Keine Requests an Drittanbieter (Schriften lokal gebündelt).
- Ressourcenziel: Image < 30 MB, RAM im Leerlauf < 40 MB.
- Testdaten ohne echte Personendaten (`test@example.org`).

## Dateistruktur nach Phase 1

```
cmd/pistonary/main.go                    Start, Config, Wiring, Graceful Shutdown
internal/config/config.go (+_test)       Umgebungsvariablen
internal/storage/db.go (+_test)          SQLite öffnen, Migrationen anwenden
internal/storage/migrations/0001_users.sql
internal/storage/migrations/0002_cars.sql
internal/storage/storagetest/storagetest.go   Test-DB-Helfer
internal/apperr/apperr.go                Fachliche Fehler (Validation, NotFound, Forbidden)
internal/httpx/httpx.go (+_test)         JSON-Helfer, Fehler-Mapping, JSONOnly-Middleware
internal/httpx/httpxtest/httpxtest.go    Test-Helfer für Handler
internal/auth/store.go (+_test)          Benutzer, Passwörter, Sessions
internal/auth/handler.go (+_test)        /api/auth/*, Require-Middleware
internal/cars/car.go                     Car/Input, Validierung
internal/cars/store.go (+_test)          SQL, Access-Prüfung
internal/cars/handler.go                 /api/cars/*
internal/server/server.go (+_test)       Router, Frontend-Auslieferung
web/embed.go                             go:embed des Vite-Builds
web/package.json, vite.config.js, index.html
web/public/favicon-*.png
web/src/main.js, App.svelte
web/src/styles/app.css                   CSS aus dem Prototyp
web/src/lib/api.js, router.svelte.js, icons.js
web/src/lib/format.js (+.test.js)        Formatierung, Einheiten
web/src/lib/carform.js (+.test.js)       Formular <-> API-Umwandlung
web/src/components/Layout.svelte, PageHead.svelte
web/src/views/Login.svelte, Garage.svelte, CarForm.svelte
Dockerfile, .dockerignore, docker-compose.yml, README.md, .gitignore
prototype/pistonary.html                 Referenz (nicht ausgeliefert)
```

---

### Task 1: Repo umstellen und Konfiguration

Alte React/Express-App entfernen (bleibt über Tag `v1-legacy` erreichbar), Prototyp und Doku einchecken, Go-Modul anlegen, Konfiguration aus Umgebungsvariablen.

**Files:**
- Delete: `src/`, `index.html`, `package.json`, `package-lock.json`, `tsconfig*.json`, `vite.config.ts`, `eslint.config.js`, `INSTALLATION.md`, `Dockerfile`, `docker-compose.yml`, `.dockerignore`, `.env`, `public/vite.svg`
- Move: `public/favicon-dark.png`, `public/favicon-light.png` → `web/public/`
- Create: `go.mod`, `internal/config/config.go`, `internal/config/config_test.go`
- Modify: `.gitignore` (komplett ersetzen)

**Interfaces:**
- Produces: `config.Config{Addr, DataDir string; AllowSignup, SecureCookies bool}`, `config.FromEnv(get func(string) string) config.Config`

- [ ] **Step 1: Legacy-Tag setzen und Branch prüfen**

```powershell
git switch feature/remake
git tag v1-legacy main
git status -sb
```
Expected: `## feature/remake`, nur `?? prototype/` und `?? docs/` als ungetrackt.

- [ ] **Step 2: Alte App entfernen, Favicons verschieben**

```powershell
New-Item -ItemType Directory -Force web\public | Out-Null
git mv public/favicon-dark.png web/public/favicon-dark.png
git mv public/favicon-light.png web/public/favicon-light.png
git rm -r -q src public/vite.svg index.html package.json package-lock.json tsconfig.json tsconfig.app.json tsconfig.node.json tsconfig.server.json vite.config.ts eslint.config.js INSTALLATION.md Dockerfile docker-compose.yml .dockerignore .env
```

- [ ] **Step 3: `.gitignore` ersetzen**

```gitignore
# Go
/pistonary
/pistonary.exe

# Daten
/data/
*.db
*.db-wal
*.db-shm

# Frontend
web/node_modules/
web/dist/*
!web/dist/.gitkeep

# Editor / OS
.vscode/*
!.vscode/extensions.json
.idea
.DS_Store
*.log
.env
```

- [ ] **Step 4: Go-Modul anlegen**

```powershell
go mod init github.com/TigerKnight555/Pistonary
```
Expected: `go.mod` mit `module github.com/TigerKnight555/Pistonary` und `go 1.26.x`.

- [ ] **Step 5: Failing Test für Config schreiben** – `internal/config/config_test.go`

```go
package config

import "testing"

func TestFromEnvDefaults(t *testing.T) {
	c := FromEnv(func(string) string { return "" })
	if c.Addr != ":8080" || c.DataDir != "./data" || !c.AllowSignup || c.SecureCookies {
		t.Fatalf("unerwartete Defaults: %+v", c)
	}
}

func TestFromEnvOverrides(t *testing.T) {
	env := map[string]string{
		"PISTONARY_ADDR":           ":9000",
		"PISTONARY_DATA_DIR":       "/data",
		"PISTONARY_ALLOW_SIGNUP":   "false",
		"PISTONARY_SECURE_COOKIES": "TRUE",
	}
	c := FromEnv(func(k string) string { return env[k] })
	if c.Addr != ":9000" || c.DataDir != "/data" || c.AllowSignup || !c.SecureCookies {
		t.Fatalf("Overrides nicht übernommen: %+v", c)
	}
}
```

- [ ] **Step 6: Test laufen lassen**

Run: `go test ./internal/config/`
Expected: FAIL, `undefined: FromEnv`

- [ ] **Step 7: Implementierung** – `internal/config/config.go`

```go
// Package config liest die Konfiguration aus Umgebungsvariablen.
package config

import "strings"

type Config struct {
	Addr          string // Listen-Adresse, z. B. ":8080"
	DataDir       string // Verzeichnis für Datenbank und Uploads
	AllowSignup   bool   // Registrierung neuer Konten erlaubt
	SecureCookies bool   // Session-Cookie nur über HTTPS senden
}

// FromEnv baut die Konfiguration; get ist in Produktion os.Getenv.
func FromEnv(get func(string) string) Config {
	c := Config{Addr: ":8080", DataDir: "./data", AllowSignup: true}
	if v := get("PISTONARY_ADDR"); v != "" {
		c.Addr = v
	}
	if v := get("PISTONARY_DATA_DIR"); v != "" {
		c.DataDir = v
	}
	if v := get("PISTONARY_ALLOW_SIGNUP"); v != "" {
		c.AllowSignup = parseBool(v)
	}
	if v := get("PISTONARY_SECURE_COOKIES"); v != "" {
		c.SecureCookies = parseBool(v)
	}
	return c
}

func parseBool(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "ja", "on":
		return true
	}
	return false
}
```

- [ ] **Step 8: Test laufen lassen**

Run: `go test ./internal/config/`
Expected: `ok  github.com/TigerKnight555/Pistonary/internal/config`

- [ ] **Step 9: Commit**

```powershell
git add -A
git commit -m "chore: alte App entfernen, Prototyp und Remake-Doku einchecken, Go-Config"
```

---

### Task 2: SQLite und Migrationen

**Files:**
- Create: `internal/storage/db.go`, `internal/storage/db_test.go`, `internal/storage/migrations/0001_users.sql`, `internal/storage/storagetest/storagetest.go`

**Interfaces:**
- Produces: `storage.DB` (bettet `*sql.DB` ein, Feld `DB`), `storage.Open(path string) (*storage.DB, error)`; `storagetest.Open(t testing.TB) *storage.DB`; Tabellen `users(id, name, email, password_hash, settings, created_at)`, `sessions(token_hash, user_id, expires_at)`

- [ ] **Step 1: Abhängigkeit holen**

```powershell
go get modernc.org/sqlite@latest
```

- [ ] **Step 2: Migration 0001** – `internal/storage/migrations/0001_users.sql`

```sql
CREATE TABLE users (
	id            INTEGER PRIMARY KEY,
	name          TEXT NOT NULL,
	email         TEXT NOT NULL UNIQUE COLLATE NOCASE,
	password_hash TEXT NOT NULL,
	settings      TEXT NOT NULL DEFAULT '{}',
	created_at    TEXT NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE sessions (
	token_hash TEXT PRIMARY KEY,
	user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	expires_at INTEGER NOT NULL
);
CREATE INDEX idx_sessions_user ON sessions(user_id);
```

- [ ] **Step 3: Failing Test** – `internal/storage/db_test.go`

```go
package storage

import (
	"path/filepath"
	"testing"
)

func TestOpenAppliesMigrations(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='users'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatal("Tabelle users fehlt")
	}
	var fk int
	if err := db.QueryRow(`PRAGMA foreign_keys`).Scan(&fk); err != nil {
		t.Fatal(err)
	}
	if fk != 1 {
		t.Fatal("foreign_keys ist nicht aktiv")
	}
}

func TestOpenIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	var first int
	db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&first)
	db.Close()

	db, err = Open(path)
	if err != nil {
		t.Fatalf("zweites Öffnen: %v", err)
	}
	defer db.Close()
	var second int
	db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&second)
	if first == 0 || first != second {
		t.Fatalf("Migrationen: erst %d, dann %d", first, second)
	}
}
```

- [ ] **Step 4: Test laufen lassen**

Run: `go test ./internal/storage/`
Expected: FAIL, `undefined: Open`

- [ ] **Step 5: Implementierung** – `internal/storage/db.go`

```go
// Package storage öffnet die SQLite-Datenbank und wendet Migrationen an.
package storage

import (
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrations embed.FS

// DB ist die geöffnete Datenbank. Stores bekommen db.DB (*sql.DB).
type DB struct{ *sql.DB }

func Open(path string) (*DB, error) {
	sqldb, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)")
	if err != nil {
		return nil, err
	}
	// Eine Verbindung reicht für einen Homeserver und verhindert SQLITE_BUSY
	// bei parallelen Schreibzugriffen.
	sqldb.SetMaxOpenConns(1)
	db := &DB{sqldb}
	if err := db.migrate(); err != nil {
		sqldb.Close()
		return nil, err
	}
	return db, nil
}

// migrate wendet alle noch nicht eingespielten migrations/NNNN_name.sql in
// Nummernreihenfolge an, jede in einer eigenen Transaktion.
func (db *DB) migrate() error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version    INTEGER PRIMARY KEY,
		applied_at TEXT NOT NULL)`); err != nil {
		return err
	}
	entries, err := fs.ReadDir(migrations, "migrations")
	if err != nil {
		return err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, e := range entries {
		name := e.Name()
		version, err := strconv.Atoi(strings.SplitN(name, "_", 2)[0])
		if err != nil {
			return fmt.Errorf("migration %s: Dateiname muss mit einer Nummer beginnen", name)
		}
		var done int
		if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version = ?`, version).Scan(&done); err != nil {
			return err
		}
		if done > 0 {
			continue
		}
		body, err := migrations.ReadFile("migrations/" + name)
		if err != nil {
			return err
		}
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(string(body)); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %s: %w", name, err)
		}
		if _, err := tx.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES(?, ?)`,
			version, time.Now().UTC().Format(time.RFC3339)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}
```

- [ ] **Step 6: Test-Helfer** – `internal/storage/storagetest/storagetest.go`

```go
// Package storagetest stellt eine frische Test-Datenbank bereit.
package storagetest

import (
	"path/filepath"
	"testing"

	"github.com/TigerKnight555/Pistonary/internal/storage"
)

func Open(t testing.TB) *storage.DB {
	t.Helper()
	db, err := storage.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}
```

- [ ] **Step 7: Tests laufen lassen**

Run: `go mod tidy; go test ./internal/storage/...`
Expected: `ok  .../internal/storage`, `?  .../storagetest [no test files]`

- [ ] **Step 8: Commit**

```powershell
git add -A
git commit -m "feat(storage): SQLite mit versionierten Migrationen, Tabellen users und sessions"
```

---

### Task 3: Benutzer und Sessions

**Files:**
- Create: `internal/apperr/apperr.go`, `internal/auth/store.go`, `internal/auth/store_test.go`

**Interfaces:**
- Consumes: `storagetest.Open(t)`, Tabellen `users`, `sessions`
- Produces:
  - `apperr.ErrNotFound`, `apperr.ErrForbidden`, `apperr.ValidationError{Msg string}`, `apperr.Invalid(msg string) error`
  - `auth.User{ID int64 "id"; Name string "name"; Email string "email"}`
  - `auth.NewStore(db *sql.DB) *auth.Store`
  - `(*Store).Register(ctx, name, email, password string) (User, error)` – Fehler: `apperr.ValidationError`, `auth.ErrEmailTaken`
  - `(*Store).Authenticate(ctx, email, password string) (User, error)` – Fehler: `auth.ErrInvalidCredentials`
  - `(*Store).CreateSession(ctx, userID int64) (token string, err error)`
  - `(*Store).UserBySession(ctx, token string) (User, error)` – Fehler: `auth.ErrNoSession`
  - `(*Store).DeleteSession(ctx, token string) error`, `(*Store).PruneSessions(ctx) error`
  - Konstanten `auth.MinPasswordLen = 8`, `auth.SessionTTL = 30 Tage`

- [ ] **Step 1: Fachliche Fehler** – `internal/apperr/apperr.go`

```go
// Package apperr enthält fachliche Fehler, die httpx auf HTTP-Status abbildet.
package apperr

import "errors"

var (
	ErrNotFound  = errors.New("nicht gefunden")
	ErrForbidden = errors.New("keine Berechtigung")
)

// ValidationError ist ein Eingabefehler, dessen Text dem Benutzer gezeigt wird.
type ValidationError struct{ Msg string }

func (e ValidationError) Error() string { return e.Msg }

func Invalid(msg string) error { return ValidationError{Msg: msg} }
```

- [ ] **Step 2: Abhängigkeit holen**

```powershell
go get golang.org/x/crypto@latest
```

- [ ] **Step 3: Failing Tests** – `internal/auth/store_test.go`

```go
package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/storage/storagetest"
)

var ctx = context.Background()

func newStore(t *testing.T) *Store {
	s := NewStore(storagetest.Open(t).DB)
	s.cost = bcrypt.MinCost // schnelle Tests
	return s
}

func TestRegisterAndAuthenticate(t *testing.T) {
	s := newStore(t)
	u, err := s.Register(ctx, " Test ", " Test@Example.org ", "geheim123")
	if err != nil {
		t.Fatal(err)
	}
	if u.ID == 0 || u.Name != "Test" || u.Email != "test@example.org" {
		t.Fatalf("unerwarteter Benutzer: %+v", u)
	}
	got, err := s.Authenticate(ctx, "TEST@example.org", "geheim123")
	if err != nil || got.ID != u.ID {
		t.Fatalf("Authenticate: %+v, %v", got, err)
	}
}

func TestRegisterRejectsDuplicateEmail(t *testing.T) {
	s := newStore(t)
	if _, err := s.Register(ctx, "A", "a@example.org", "geheim123"); err != nil {
		t.Fatal(err)
	}
	_, err := s.Register(ctx, "B", "A@example.org", "geheim123")
	if !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("erwartet ErrEmailTaken, bekommen %v", err)
	}
}

func TestRegisterValidation(t *testing.T) {
	s := newStore(t)
	cases := []struct{ name, email, pw string }{
		{"", "a@example.org", "geheim123"},
		{"A", "keine-mail", "geheim123"},
		{"A", "a@example.org", "kurz"},
	}
	for _, c := range cases {
		_, err := s.Register(ctx, c.name, c.email, c.pw)
		var ve apperr.ValidationError
		if !errors.As(err, &ve) {
			t.Errorf("%+v: erwartet ValidationError, bekommen %v", c, err)
		}
	}
}

func TestAuthenticateWrongPassword(t *testing.T) {
	s := newStore(t)
	s.Register(ctx, "A", "a@example.org", "geheim123")
	if _, err := s.Authenticate(ctx, "a@example.org", "falsch123"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("falsches Passwort: %v", err)
	}
	if _, err := s.Authenticate(ctx, "nobody@example.org", "geheim123"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("unbekannte E-Mail: %v", err)
	}
}

func TestSessionLifecycle(t *testing.T) {
	s := newStore(t)
	u, _ := s.Register(ctx, "A", "a@example.org", "geheim123")
	token, err := s.CreateSession(ctx, u.ID)
	if err != nil || len(token) < 40 {
		t.Fatalf("CreateSession: %q, %v", token, err)
	}
	got, err := s.UserBySession(ctx, token)
	if err != nil || got.ID != u.ID {
		t.Fatalf("UserBySession: %+v, %v", got, err)
	}
	if err := s.DeleteSession(ctx, token); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UserBySession(ctx, token); !errors.Is(err, ErrNoSession) {
		t.Fatalf("nach Logout: %v", err)
	}
}

func TestSessionExpires(t *testing.T) {
	s := newStore(t)
	u, _ := s.Register(ctx, "A", "a@example.org", "geheim123")
	token, _ := s.CreateSession(ctx, u.ID)
	s.now = func() time.Time { return time.Now().Add(SessionTTL + time.Hour) }
	if _, err := s.UserBySession(ctx, token); !errors.Is(err, ErrNoSession) {
		t.Fatalf("abgelaufene Session gilt noch: %v", err)
	}
	if err := s.PruneSessions(ctx); err != nil {
		t.Fatal(err)
	}
}
```

- [ ] **Step 4: Tests laufen lassen**

Run: `go test ./internal/auth/`
Expected: FAIL, `undefined: NewStore`

- [ ] **Step 5: Implementierung** – `internal/auth/store.go`

```go
// Package auth verwaltet Benutzer, Passwörter und Sessions.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

const (
	MinPasswordLen = 8
	SessionTTL     = 30 * 24 * time.Hour
)

var (
	ErrEmailTaken         = errors.New("Diese E-Mail ist schon registriert.")
	ErrInvalidCredentials = errors.New("E-Mail oder Passwort ist falsch.")
	ErrNoSession          = errors.New("keine gültige Sitzung")
)

type User struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

type Store struct {
	db   *sql.DB
	now  func() time.Time
	cost int
}

func NewStore(db *sql.DB) *Store {
	return &Store{db: db, now: time.Now, cost: bcrypt.DefaultCost}
}

func normalizeEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

func (s *Store) Register(ctx context.Context, name, email, password string) (User, error) {
	name, email = strings.TrimSpace(name), normalizeEmail(email)
	switch {
	case name == "":
		return User{}, apperr.Invalid("Bitte einen Namen angeben.")
	case !strings.Contains(email, "@"):
		return User{}, apperr.Invalid("Bitte eine gültige E-Mail angeben.")
	case len(password) < MinPasswordLen:
		return User{}, apperr.Invalid(fmt.Sprintf("Das Passwort braucht mindestens %d Zeichen.", MinPasswordLen))
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), s.cost)
	if errors.Is(err, bcrypt.ErrPasswordTooLong) {
		return User{}, apperr.Invalid("Das Passwort darf höchstens 72 Zeichen haben.")
	}
	if err != nil {
		return User{}, err
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO users(name, email, password_hash) VALUES(?, ?, ?)`, name, email, string(hash))
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return User{}, ErrEmailTaken
		}
		return User{}, err
	}
	id, err := res.LastInsertId()
	return User{ID: id, Name: name, Email: email}, err
}

func (s *Store) Authenticate(ctx context.Context, email, password string) (User, error) {
	var u User
	var hash string
	err := s.db.QueryRowContext(ctx,
		`SELECT id, name, email, password_hash FROM users WHERE email = ?`, normalizeEmail(email)).
		Scan(&u.ID, &u.Name, &u.Email, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrInvalidCredentials
	}
	if err != nil {
		return User{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return User{}, ErrInvalidCredentials
	}
	return u, nil
}

// Tokens liegen nur als SHA-256 in der DB; ein DB-Leak öffnet keine Sessions.
func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

func (s *Store) CreateSession(ctx context.Context, userID int64) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions(token_hash, user_id, expires_at) VALUES(?, ?, ?)`,
		hashToken(token), userID, s.now().Add(SessionTTL).Unix())
	return token, err
}

func (s *Store) UserBySession(ctx context.Context, token string) (User, error) {
	var u User
	err := s.db.QueryRowContext(ctx, `
		SELECT u.id, u.name, u.email FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.expires_at > ?`, hashToken(token), s.now().Unix()).
		Scan(&u.ID, &u.Name, &u.Email)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNoSession
	}
	return u, err
}

func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hashToken(token))
	return err
}

func (s *Store) PruneSessions(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, s.now().Unix())
	return err
}
```

- [ ] **Step 6: Tests laufen lassen**

Run: `go mod tidy; go test ./internal/auth/`
Expected: `ok  .../internal/auth`

- [ ] **Step 7: Commit**

```powershell
git add -A
git commit -m "feat(auth): Benutzer mit bcrypt, Sessions mit gehashten Tokens"
```

---

### Task 4: HTTP-Helfer und Auth-API

**Files:**
- Create: `internal/httpx/httpx.go`, `internal/httpx/httpx_test.go`, `internal/httpx/httpxtest/httpxtest.go`, `internal/auth/handler.go`, `internal/auth/handler_test.go`

**Interfaces:**
- Consumes: `auth.Store` (Task 3), `apperr` (Task 3)
- Produces:
  - `httpx.WriteJSON(w, status int, v any)`, `httpx.WriteError(w, status int, msg string)`, `httpx.WriteAppError(w, err error)`, `httpx.DecodeJSON(w, r, v any) error`, `httpx.JSONOnly(next http.Handler) http.Handler`, `httpx.PathID(r, name string) (int64, bool)`
  - `httpxtest.Call(t, h http.Handler, method, path string, body any, cookies []*http.Cookie) *httptest.ResponseRecorder`
  - `auth.Handler{Store *Store; AllowSignup, SecureCookies bool}`, `(*Handler).Routes(mux *http.ServeMux)`, `(*Handler).Require(next http.Handler) http.Handler`, `auth.UserFrom(ctx) (User, bool)`, `auth.CookieName = "pistonary_session"`
  - Endpunkte: `POST /api/auth/register` (201 + User), `POST /api/auth/login` (200 + User), `POST /api/auth/logout` (204), `GET /api/auth/me` (200 + User | 401), `GET /api/auth/config` (200 `{"allowSignup": bool}`)

- [ ] **Step 1: Failing Test für httpx** – `internal/httpx/httpx_test.go`

```go
package httpx

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

func TestJSONOnly(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	h := JSONOnly(ok)
	cases := []struct {
		method, ct string
		want       int
	}{
		{"GET", "", 204},
		{"POST", "text/plain", 415},
		{"POST", "application/x-www-form-urlencoded", 415},
		{"POST", "application/json", 204},
		{"DELETE", "application/json; charset=utf-8", 204},
	}
	for _, c := range cases {
		req := httptest.NewRequest(c.method, "/x", strings.NewReader("{}"))
		if c.ct != "" {
			req.Header.Set("Content-Type", c.ct)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s %q: %d, erwartet %d", c.method, c.ct, rec.Code, c.want)
		}
	}
}

func TestWriteAppError(t *testing.T) {
	cases := []struct {
		err  error
		want int
	}{
		{apperr.Invalid("kaputt"), 400},
		{apperr.ErrNotFound, 404},
		{apperr.ErrForbidden, 403},
		{errors.New("boom"), 500},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		WriteAppError(rec, c.err)
		if rec.Code != c.want {
			t.Errorf("%v: %d, erwartet %d", c.err, rec.Code, c.want)
		}
	}
	rec := httptest.NewRecorder()
	WriteAppError(rec, apperr.Invalid("kaputt"))
	if !strings.Contains(rec.Body.String(), `"error":"kaputt"`) {
		t.Errorf("Body: %s", rec.Body)
	}
}
```

- [ ] **Step 2: Test laufen lassen**

Run: `go test ./internal/httpx/`
Expected: FAIL, `undefined: JSONOnly`

- [ ] **Step 3: Implementierung** – `internal/httpx/httpx.go`

```go
// Package httpx enthält gemeinsame HTTP-Helfer für alle Fachpakete.
package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

const maxBody = 1 << 20 // 1 MiB reicht für alle JSON-Anfragen

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

func WriteError(w http.ResponseWriter, status int, msg string) {
	WriteJSON(w, status, map[string]string{"error": msg})
}

// WriteAppError bildet fachliche Fehler auf HTTP-Status ab. Unbekannte Fehler
// werden geloggt und nur allgemein gemeldet.
func WriteAppError(w http.ResponseWriter, err error) {
	var ve apperr.ValidationError
	switch {
	case errors.As(err, &ve):
		WriteError(w, http.StatusBadRequest, ve.Msg)
	case errors.Is(err, apperr.ErrNotFound):
		WriteError(w, http.StatusNotFound, "Nicht gefunden.")
	case errors.Is(err, apperr.ErrForbidden):
		WriteError(w, http.StatusForbidden, "Keine Berechtigung.")
	default:
		log.Printf("interner Fehler: %v", err)
		WriteError(w, http.StatusInternalServerError, "Interner Fehler.")
	}
}

func DecodeJSON(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return apperr.Invalid(fmt.Sprintf("Ungültige Anfrage: %v", err))
	}
	return nil
}

// JSONOnly lehnt schreibende Anfragen ohne JSON-Content-Type ab. Browser
// schicken solche Anfragen von fremden Seiten nicht ohne CORS-Preflight,
// das schützt zusammen mit SameSite=Lax vor CSRF.
func JSONOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
				WriteError(w, http.StatusUnsupportedMediaType, "Content-Type muss application/json sein.")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// PathID liest einen positiven Integer-Pfadparameter wie {id}.
func PathID(r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	return id, err == nil && id > 0
}
```

- [ ] **Step 4: Test-Helfer** – `internal/httpx/httpxtest/httpxtest.go`

```go
// Package httpxtest vereinfacht Handler-Tests.
package httpxtest

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Call schickt eine JSON-Anfrage an h und liefert die Antwort.
func Call(t testing.TB, h http.Handler, method, path string, body any, cookies []*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		rd = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, rd)
	req.Header.Set("Content-Type", "application/json")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}
```

- [ ] **Step 5: httpx-Tests laufen lassen**

Run: `go test ./internal/httpx/...`
Expected: `ok  .../internal/httpx`

- [ ] **Step 6: Failing Test für Auth-Handler** – `internal/auth/handler_test.go`

```go
package auth

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/TigerKnight555/Pistonary/internal/httpx"
	"github.com/TigerKnight555/Pistonary/internal/httpx/httpxtest"
	"github.com/TigerKnight555/Pistonary/internal/storage/storagetest"
)

func newHandler(t *testing.T, allowSignup bool) http.Handler {
	s := NewStore(storagetest.Open(t).DB)
	s.cost = bcrypt.MinCost
	mux := http.NewServeMux()
	(&Handler{Store: s, AllowSignup: allowSignup}).Routes(mux)
	return httpx.JSONOnly(mux)
}

var creds = map[string]string{"name": "Test", "email": "test@example.org", "password": "geheim123"}

func TestAuthFlow(t *testing.T) {
	h := newHandler(t, true)
	reg := httpxtest.Call(t, h, "POST", "/api/auth/register", creds, nil)
	if reg.Code != http.StatusCreated {
		t.Fatalf("register: %d %s", reg.Code, reg.Body)
	}
	cookies := reg.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != CookieName || !cookies[0].HttpOnly {
		t.Fatalf("Session-Cookie fehlt oder ist nicht HttpOnly: %+v", cookies)
	}

	me := httpxtest.Call(t, h, "GET", "/api/auth/me", nil, cookies)
	var u User
	json.Unmarshal(me.Body.Bytes(), &u)
	if me.Code != 200 || u.Email != "test@example.org" {
		t.Fatalf("me: %d %s", me.Code, me.Body)
	}

	if out := httpxtest.Call(t, h, "POST", "/api/auth/logout", nil, cookies); out.Code != http.StatusNoContent {
		t.Fatalf("logout: %d", out.Code)
	}
	if again := httpxtest.Call(t, h, "GET", "/api/auth/me", nil, cookies); again.Code != http.StatusUnauthorized {
		t.Fatalf("me nach logout: %d", again.Code)
	}

	login := httpxtest.Call(t, h, "POST", "/api/auth/login",
		map[string]string{"email": "TEST@example.org", "password": "geheim123"}, nil)
	if login.Code != 200 || len(login.Result().Cookies()) != 1 {
		t.Fatalf("login: %d %s", login.Code, login.Body)
	}
}

func TestRegisterDuplicate(t *testing.T) {
	h := newHandler(t, true)
	httpxtest.Call(t, h, "POST", "/api/auth/register", creds, nil)
	if rec := httpxtest.Call(t, h, "POST", "/api/auth/register", creds, nil); rec.Code != http.StatusConflict {
		t.Fatalf("doppelte E-Mail: %d", rec.Code)
	}
}

func TestRegisterDisabled(t *testing.T) {
	h := newHandler(t, false)
	if rec := httpxtest.Call(t, h, "POST", "/api/auth/register", creds, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("register trotz Sperre: %d", rec.Code)
	}
	cfg := httpxtest.Call(t, h, "GET", "/api/auth/config", nil, nil)
	if !strings.Contains(cfg.Body.String(), `"allowSignup":false`) {
		t.Fatalf("config: %s", cfg.Body)
	}
}

func TestLoginWrongPassword(t *testing.T) {
	h := newHandler(t, true)
	httpxtest.Call(t, h, "POST", "/api/auth/register", creds, nil)
	rec := httpxtest.Call(t, h, "POST", "/api/auth/login",
		map[string]string{"email": "test@example.org", "password": "falsch123"}, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("falsches Passwort: %d", rec.Code)
	}
}

func TestMeWithoutCookie(t *testing.T) {
	h := newHandler(t, true)
	if rec := httpxtest.Call(t, h, "GET", "/api/auth/me", nil, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("ohne Cookie: %d", rec.Code)
	}
}
```

- [ ] **Step 7: Test laufen lassen**

Run: `go test ./internal/auth/`
Expected: FAIL, `undefined: Handler`

- [ ] **Step 8: Implementierung** – `internal/auth/handler.go`

```go
package auth

import (
	"context"
	"errors"
	"net/http"

	"github.com/TigerKnight555/Pistonary/internal/httpx"
)

const CookieName = "pistonary_session"

type ctxKey struct{}

func withUser(ctx context.Context, u User) context.Context { return context.WithValue(ctx, ctxKey{}, u) }

// UserFrom liefert den angemeldeten Benutzer (nur hinter Require gesetzt).
func UserFrom(ctx context.Context) (User, bool) {
	u, ok := ctx.Value(ctxKey{}).(User)
	return u, ok
}

type Handler struct {
	Store         *Store
	AllowSignup   bool
	SecureCookies bool
}

func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/auth/config", h.handleConfig)
	mux.HandleFunc("POST /api/auth/register", h.handleRegister)
	mux.HandleFunc("POST /api/auth/login", h.handleLogin)
	mux.HandleFunc("POST /api/auth/logout", h.handleLogout)
	mux.Handle("GET /api/auth/me", h.Require(http.HandlerFunc(h.handleMe)))
}

// Require lässt nur Anfragen mit gültiger Session durch und legt den
// Benutzer in den Context.
func (h *Handler) Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(CookieName)
		if err != nil {
			httpx.WriteError(w, http.StatusUnauthorized, "Bitte anmelden.")
			return
		}
		u, err := h.Store.UserBySession(r.Context(), c.Value)
		if errors.Is(err, ErrNoSession) {
			httpx.WriteError(w, http.StatusUnauthorized, "Bitte anmelden.")
			return
		}
		if err != nil {
			httpx.WriteAppError(w, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(withUser(r.Context(), u)))
	})
}

type credentials struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *Handler) handleConfig(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"allowSignup": h.AllowSignup})
}

func (h *Handler) handleRegister(w http.ResponseWriter, r *http.Request) {
	if !h.AllowSignup {
		httpx.WriteError(w, http.StatusForbidden, "Die Registrierung ist deaktiviert.")
		return
	}
	var c credentials
	if err := httpx.DecodeJSON(w, r, &c); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	u, err := h.Store.Register(r.Context(), c.Name, c.Email, c.Password)
	if errors.Is(err, ErrEmailTaken) {
		httpx.WriteError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	h.startSession(w, r, u, http.StatusCreated)
}

func (h *Handler) handleLogin(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if err := httpx.DecodeJSON(w, r, &c); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	u, err := h.Store.Authenticate(r.Context(), c.Email, c.Password)
	if errors.Is(err, ErrInvalidCredentials) {
		httpx.WriteError(w, http.StatusUnauthorized, err.Error())
		return
	}
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	h.startSession(w, r, u, http.StatusOK)
}

func (h *Handler) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(CookieName); err == nil {
		if err := h.Store.DeleteSession(r.Context(), c.Value); err != nil {
			httpx.WriteAppError(w, err)
			return
		}
	}
	http.SetCookie(w, h.cookie("", -1))
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleMe(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	httpx.WriteJSON(w, http.StatusOK, u)
}

func (h *Handler) startSession(w http.ResponseWriter, r *http.Request, u User, status int) {
	token, err := h.Store.CreateSession(r.Context(), u.ID)
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	http.SetCookie(w, h.cookie(token, int(SessionTTL.Seconds())))
	httpx.WriteJSON(w, status, u)
}

func (h *Handler) cookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     CookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   h.SecureCookies,
		SameSite: http.SameSiteLaxMode,
	}
}
```

- [ ] **Step 9: Tests laufen lassen**

Run: `go test ./internal/...`
Expected: alle Pakete `ok`

- [ ] **Step 10: Commit**

```powershell
git add -A
git commit -m "feat(api): HTTP-Helfer mit CSRF-Schutz, Auth-Endpunkte mit Session-Cookie"
```

---

### Task 5: Fahrzeuge – Datenmodell und Store

**Files:**
- Create: `internal/storage/migrations/0002_cars.sql`, `internal/cars/car.go`, `internal/cars/store.go`, `internal/cars/store_test.go`

**Interfaces:**
- Consumes: `apperr`, `storagetest.Open(t)`, Tabelle `users`
- Produces:
  - `cars.Fuels`, `cars.Transmissions` (`[]string`)
  - `cars.Input` (JSON: `manufacturer, model, year, powerPs, powerUnit, fuel, transmission, engineCcm, mileageKm, odoUnit, plate, notes, taxCents, insuranceCents, purchaseDate, purchasePriceCents`), `(*Input).Normalize() error`
  - `cars.Car` = `{ID "id", OwnerID "ownerId", Input (eingebettet), CreatedAt "createdAt"}`
  - `cars.Role` (`RoleNone`, `RoleShared`, `RoleOwner`)
  - `cars.NewStore(db *sql.DB) *cars.Store`
  - `(*Store).Access(ctx, userID, carID int64) (Role, error)` – fremd/unbekannt: `apperr.ErrNotFound`
  - `(*Store).List(ctx, userID) ([]Car, error)` (nie nil), `Get(ctx, userID, carID) (Car, error)`, `Create(ctx, userID int64, in Input) (Car, error)`, `Update(ctx, userID, carID int64, in Input) (Car, error)`, `Delete(ctx, userID, carID int64) error`

- [ ] **Step 1: Migration 0002** – `internal/storage/migrations/0002_cars.sql`

```sql
CREATE TABLE cars (
	id                   INTEGER PRIMARY KEY,
	owner_id             INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	manufacturer         TEXT NOT NULL,
	model                TEXT NOT NULL,
	year                 INTEGER,
	power_ps             INTEGER,
	power_unit           TEXT NOT NULL DEFAULT 'PS' CHECK (power_unit IN ('PS', 'kW')),
	fuel                 TEXT NOT NULL DEFAULT '',
	transmission         TEXT NOT NULL DEFAULT '',
	engine_ccm           INTEGER,
	mileage_km           REAL,
	odo_unit             TEXT NOT NULL DEFAULT 'km' CHECK (odo_unit IN ('km', 'mi')),
	plate                TEXT NOT NULL DEFAULT '',
	notes                TEXT NOT NULL DEFAULT '',
	tax_cents            INTEGER,
	insurance_cents      INTEGER,
	purchase_date        TEXT,
	purchase_price_cents INTEGER,
	created_at           TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX idx_cars_owner ON cars(owner_id);
```

`power_ps` speichert die Leistung immer in PS, `power_unit` nur die Anzeige-Einheit (wie `powerUnit` im Prototyp). `mileage_km` ist der Tachostand beim Kauf, immer in km.

- [ ] **Step 2: Datenmodell** – `internal/cars/car.go`

```go
// Package cars verwaltet Fahrzeuge und die Zugriffsrechte darauf.
package cars

import (
	"slices"
	"strings"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

var (
	Fuels         = []string{"Benzin", "Diesel", "Elektro", "Hybrid", "Wasserstoff", "Erdgas"}
	Transmissions = []string{"Manuell", "Automatik", "CVT", "Doppelkupplung"}
)

// Input sind die vom Benutzer änderbaren Felder eines Fahrzeugs.
type Input struct {
	Manufacturer       string   `json:"manufacturer"`
	Model              string   `json:"model"`
	Year               *int64   `json:"year"`
	PowerPS            *int64   `json:"powerPs"`
	PowerUnit          string   `json:"powerUnit"`
	Fuel               string   `json:"fuel"`
	Transmission       string   `json:"transmission"`
	EngineCCM          *int64   `json:"engineCcm"`
	MileageKm          *float64 `json:"mileageKm"`
	OdoUnit            string   `json:"odoUnit"`
	Plate              string   `json:"plate"`
	Notes              string   `json:"notes"`
	TaxCents           *int64   `json:"taxCents"`
	InsuranceCents     *int64   `json:"insuranceCents"`
	PurchaseDate       *string  `json:"purchaseDate"`
	PurchasePriceCents *int64   `json:"purchasePriceCents"`
}

type Car struct {
	ID      int64 `json:"id"`
	OwnerID int64 `json:"ownerId"`
	Input
	CreatedAt string `json:"createdAt"`
}

// Normalize trimmt Texte, setzt Defaults und prüft alle Felder.
func (in *Input) Normalize() error {
	in.Manufacturer = strings.TrimSpace(in.Manufacturer)
	in.Model = strings.TrimSpace(in.Model)
	in.Plate = strings.TrimSpace(in.Plate)
	in.Notes = strings.TrimSpace(in.Notes)
	if in.PowerUnit == "" {
		in.PowerUnit = "PS"
	}
	if in.OdoUnit == "" {
		in.OdoUnit = "km"
	}
	if in.PurchaseDate != nil && strings.TrimSpace(*in.PurchaseDate) == "" {
		in.PurchaseDate = nil
	}
	switch {
	case in.Manufacturer == "" || in.Model == "":
		return apperr.Invalid("Hersteller und Modell sind Pflichtfelder.")
	case in.Fuel != "" && !slices.Contains(Fuels, in.Fuel):
		return apperr.Invalid("Unbekannter Kraftstoff.")
	case in.Transmission != "" && !slices.Contains(Transmissions, in.Transmission):
		return apperr.Invalid("Unbekanntes Getriebe.")
	case in.PowerUnit != "PS" && in.PowerUnit != "kW":
		return apperr.Invalid("Leistungseinheit muss PS oder kW sein.")
	case in.OdoUnit != "km" && in.OdoUnit != "mi":
		return apperr.Invalid("Tacho-Einheit muss km oder mi sein.")
	case in.Year != nil && (*in.Year < 1885 || *in.Year > 2100):
		return apperr.Invalid("Das Baujahr ist ungültig.")
	case anyNegative(in.PowerPS, in.EngineCCM, in.TaxCents, in.InsuranceCents, in.PurchasePriceCents),
		in.MileageKm != nil && *in.MileageKm < 0:
		return apperr.Invalid("Werte dürfen nicht negativ sein.")
	}
	if in.PurchaseDate != nil {
		if _, err := time.Parse(time.DateOnly, *in.PurchaseDate); err != nil {
			return apperr.Invalid("Das Kaufdatum muss im Format JJJJ-MM-TT sein.")
		}
	}
	return nil
}

func anyNegative(vals ...*int64) bool {
	for _, v := range vals {
		if v != nil && *v < 0 {
			return true
		}
	}
	return false
}
```

- [ ] **Step 3: Failing Tests** – `internal/cars/store_test.go`

```go
package cars

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/storage/storagetest"
)

var ctx = context.Background()

func ptr[T any](v T) *T { return &v }

func insertUser(t *testing.T, db *sql.DB, email string) int64 {
	t.Helper()
	res, err := db.Exec(`INSERT INTO users(name, email, password_hash) VALUES('Test', ?, 'x')`, email)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}

// setup liefert Store und zwei Benutzer a und b.
func setup(t *testing.T) (*Store, int64, int64) {
	db := storagetest.Open(t)
	return NewStore(db.DB), insertUser(t, db.DB, "a@example.org"), insertUser(t, db.DB, "b@example.org")
}

func TestCreateAndGet(t *testing.T) {
	s, a, _ := setup(t)
	c, err := s.Create(ctx, a, Input{Manufacturer: " Toyota ", Model: "Celica", Year: ptr(int64(1991)), MileageKm: ptr(80000.5), Fuel: "Benzin"})
	if err != nil {
		t.Fatal(err)
	}
	if c.ID == 0 || c.OwnerID != a || c.Manufacturer != "Toyota" || c.OdoUnit != "km" || c.PowerUnit != "PS" || *c.MileageKm != 80000.5 || c.CreatedAt == "" {
		t.Fatalf("unerwartetes Fahrzeug: %+v", c)
	}
	got, err := s.Get(ctx, a, c.ID)
	if err != nil || got.Model != "Celica" || *got.Year != 1991 {
		t.Fatalf("Get: %+v, %v", got, err)
	}
}

func TestListOnlyOwnCars(t *testing.T) {
	s, a, b := setup(t)
	s.Create(ctx, a, Input{Manufacturer: "VW", Model: "Golf"})
	s.Create(ctx, b, Input{Manufacturer: "Opel", Model: "Astra"})
	list, err := s.List(ctx, a)
	if err != nil || len(list) != 1 || list[0].Model != "Golf" {
		t.Fatalf("List: %+v, %v", list, err)
	}
}

func TestListEmptyIsNotNil(t *testing.T) {
	s, a, _ := setup(t)
	list, err := s.List(ctx, a)
	if err != nil || list == nil || len(list) != 0 {
		t.Fatalf("leere Liste muss [] sein (nicht nil): %#v, %v", list, err)
	}
}

func TestForeignCarIsNotFound(t *testing.T) {
	s, a, b := setup(t)
	c, _ := s.Create(ctx, a, Input{Manufacturer: "VW", Model: "Golf"})
	if _, err := s.Get(ctx, b, c.ID); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("Get fremd: %v", err)
	}
	if _, err := s.Update(ctx, b, c.ID, Input{Manufacturer: "X", Model: "Y"}); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("Update fremd: %v", err)
	}
	if err := s.Delete(ctx, b, c.ID); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("Delete fremd: %v", err)
	}
	if _, err := s.Get(ctx, a, 9999); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("Get unbekannt: %v", err)
	}
}

func TestUpdateAndDelete(t *testing.T) {
	s, a, _ := setup(t)
	c, _ := s.Create(ctx, a, Input{Manufacturer: "VW", Model: "Golf"})
	u, err := s.Update(ctx, a, c.ID, Input{Manufacturer: "VW", Model: "Golf GTI", OdoUnit: "mi", TaxCents: ptr(int64(18000))})
	if err != nil || u.Model != "Golf GTI" || u.OdoUnit != "mi" || *u.TaxCents != 18000 {
		t.Fatalf("Update: %+v, %v", u, err)
	}
	if err := s.Delete(ctx, a, c.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, a, c.ID); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("nach Delete: %v", err)
	}
}

func TestValidation(t *testing.T) {
	s, a, _ := setup(t)
	cases := map[string]Input{
		"ohne Modell":       {Manufacturer: "VW"},
		"Kraftstoff":        {Manufacturer: "VW", Model: "Golf", Fuel: "Kerosin"},
		"Tacho-Einheit":     {Manufacturer: "VW", Model: "Golf", OdoUnit: "furlong"},
		"Leistungseinheit":  {Manufacturer: "VW", Model: "Golf", PowerUnit: "hp"},
		"Baujahr":           {Manufacturer: "VW", Model: "Golf", Year: ptr(int64(1700))},
		"negative Steuer":   {Manufacturer: "VW", Model: "Golf", TaxCents: ptr(int64(-1))},
		"negativer Tacho":   {Manufacturer: "VW", Model: "Golf", MileageKm: ptr(-5.0)},
		"Datumsformat":      {Manufacturer: "VW", Model: "Golf", PurchaseDate: ptr("28.11.2026")},
	}
	for name, in := range cases {
		_, err := s.Create(ctx, a, in)
		var ve apperr.ValidationError
		if !errors.As(err, &ve) {
			t.Errorf("%s: erwartet ValidationError, bekommen %v", name, err)
		}
	}
}

func TestEmptyPurchaseDateBecomesNull(t *testing.T) {
	s, a, _ := setup(t)
	c, err := s.Create(ctx, a, Input{Manufacturer: "VW", Model: "Golf", PurchaseDate: ptr("")})
	if err != nil || c.PurchaseDate != nil {
		t.Fatalf("PurchaseDate: %v, %v", c.PurchaseDate, err)
	}
}
```

- [ ] **Step 4: Tests laufen lassen**

Run: `go test ./internal/cars/`
Expected: FAIL, `undefined: NewStore`

- [ ] **Step 5: Implementierung** – `internal/cars/store.go`

```go
package cars

import (
	"context"
	"database/sql"
	"errors"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

type Role int

const (
	RoleNone   Role = iota
	RoleShared      // Mitbenutzer (Phase 8)
	RoleOwner
)

type Store struct{ db *sql.DB }

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

// Access liefert die Rolle des Benutzers für ein Fahrzeug. Einzige Stelle für
// Zugriffsrechte: Phase 8 (Teilen) ergänzt hier car_shares. Fremde Fahrzeuge
// gelten als nicht vorhanden.
func (s *Store) Access(ctx context.Context, userID, carID int64) (Role, error) {
	var owner int64
	err := s.db.QueryRowContext(ctx, `SELECT owner_id FROM cars WHERE id = ?`, carID).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return RoleNone, apperr.ErrNotFound
	}
	if err != nil {
		return RoleNone, err
	}
	if owner == userID {
		return RoleOwner, nil
	}
	return RoleNone, apperr.ErrNotFound
}

const columns = `id, owner_id, manufacturer, model, year, power_ps, power_unit, fuel, transmission,
	engine_ccm, mileage_km, odo_unit, plate, notes, tax_cents, insurance_cents, purchase_date,
	purchase_price_cents, created_at`

type scanner interface{ Scan(dest ...any) error }

func scanCar(row scanner) (Car, error) {
	var c Car
	err := row.Scan(&c.ID, &c.OwnerID, &c.Manufacturer, &c.Model, &c.Year, &c.PowerPS, &c.PowerUnit,
		&c.Fuel, &c.Transmission, &c.EngineCCM, &c.MileageKm, &c.OdoUnit, &c.Plate, &c.Notes,
		&c.TaxCents, &c.InsuranceCents, &c.PurchaseDate, &c.PurchasePriceCents, &c.CreatedAt)
	return c, err
}

func (s *Store) List(ctx context.Context, userID int64) ([]Car, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+columns+` FROM cars WHERE owner_id = ? ORDER BY manufacturer, model, id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Car{} // nie nil: die API liefert [] statt null
	for rows.Next() {
		c, err := scanCar(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) Get(ctx context.Context, userID, carID int64) (Car, error) {
	if _, err := s.Access(ctx, userID, carID); err != nil {
		return Car{}, err
	}
	return scanCar(s.db.QueryRowContext(ctx, `SELECT `+columns+` FROM cars WHERE id = ?`, carID))
}

func (s *Store) Create(ctx context.Context, userID int64, in Input) (Car, error) {
	if err := in.Normalize(); err != nil {
		return Car{}, err
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO cars(owner_id, manufacturer, model, year, power_ps,
		power_unit, fuel, transmission, engine_ccm, mileage_km, odo_unit, plate, notes, tax_cents,
		insurance_cents, purchase_date, purchase_price_cents)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		userID, in.Manufacturer, in.Model, in.Year, in.PowerPS, in.PowerUnit, in.Fuel, in.Transmission,
		in.EngineCCM, in.MileageKm, in.OdoUnit, in.Plate, in.Notes, in.TaxCents, in.InsuranceCents,
		in.PurchaseDate, in.PurchasePriceCents)
	if err != nil {
		return Car{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Car{}, err
	}
	return s.Get(ctx, userID, id)
}

func (s *Store) Update(ctx context.Context, userID, carID int64, in Input) (Car, error) {
	role, err := s.Access(ctx, userID, carID)
	if err != nil {
		return Car{}, err
	}
	if role != RoleOwner {
		return Car{}, apperr.ErrForbidden
	}
	if err := in.Normalize(); err != nil {
		return Car{}, err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE cars SET manufacturer = ?, model = ?, year = ?, power_ps = ?,
		power_unit = ?, fuel = ?, transmission = ?, engine_ccm = ?, mileage_km = ?, odo_unit = ?,
		plate = ?, notes = ?, tax_cents = ?, insurance_cents = ?, purchase_date = ?,
		purchase_price_cents = ? WHERE id = ?`,
		in.Manufacturer, in.Model, in.Year, in.PowerPS, in.PowerUnit, in.Fuel, in.Transmission,
		in.EngineCCM, in.MileageKm, in.OdoUnit, in.Plate, in.Notes, in.TaxCents, in.InsuranceCents,
		in.PurchaseDate, in.PurchasePriceCents, carID)
	if err != nil {
		return Car{}, err
	}
	return s.Get(ctx, userID, carID)
}

func (s *Store) Delete(ctx context.Context, userID, carID int64) error {
	role, err := s.Access(ctx, userID, carID)
	if err != nil {
		return err
	}
	if role != RoleOwner {
		return apperr.ErrForbidden
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM cars WHERE id = ?`, carID)
	return err
}
```

- [ ] **Step 6: Tests laufen lassen**

Run: `go test ./internal/...`
Expected: alle Pakete `ok`

- [ ] **Step 7: Commit**

```powershell
git add -A
git commit -m "feat(cars): Fahrzeug-Tabelle, Validierung und Store mit zentraler Zugriffsprüfung"
```

---

### Task 6: Fahrzeug-API, Server und Programmstart

**Files:**
- Create: `internal/cars/handler.go`, `internal/server/server.go`, `internal/server/server_test.go`, `web/embed.go`, `web/dist/.gitkeep`, `cmd/pistonary/main.go`

**Interfaces:**
- Consumes: `cars.Store`, `auth.Handler`, `auth.UserFrom`, `httpx.*`, `storage.DB`, `config.Config`
- Produces:
  - `cars.Handler{Store *Store}`, `(*Handler).Routes(mux *http.ServeMux, require func(http.Handler) http.Handler)`
  - Endpunkte (alle mit Login): `GET /api/cars` (200 `[]Car`), `GET /api/cars/options` (200 `{"fuels": [...], "transmissions": [...]}`), `POST /api/cars` (201 `Car`), `GET /api/cars/{id}` (200), `PUT /api/cars/{id}` (200), `DELETE /api/cars/{id}` (204)
  - `GET /healthz` (200 `{"status":"ok"}`), unbekannte `/api/*` → 404 JSON
  - `server.Deps{DB *storage.DB; Config config.Config; Frontend fs.FS}`, `server.New(d Deps) http.Handler`
  - `web.Dist() fs.FS`

- [ ] **Step 1: Failing Integrationstest** – `internal/server/server_test.go`

```go
package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/TigerKnight555/Pistonary/internal/config"
	"github.com/TigerKnight555/Pistonary/internal/httpx/httpxtest"
	"github.com/TigerKnight555/Pistonary/internal/storage/storagetest"
)

func newServer(t *testing.T) http.Handler {
	return New(Deps{DB: storagetest.Open(t), Config: config.Config{AllowSignup: true}})
}

func register(t *testing.T, h http.Handler, email string) []*http.Cookie {
	t.Helper()
	rec := httpxtest.Call(t, h, "POST", "/api/auth/register",
		map[string]string{"name": "Test", "email": email, "password": "geheim123"}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("register %s: %d %s", email, rec.Code, rec.Body)
	}
	return rec.Result().Cookies()
}

func TestHealthz(t *testing.T) {
	rec := httpxtest.Call(t, newServer(t), "GET", "/healthz", nil, nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"ok"`) {
		t.Fatalf("healthz: %d %s", rec.Code, rec.Body)
	}
}

func TestUnknownAPIIsJSON404(t *testing.T) {
	rec := httpxtest.Call(t, newServer(t), "GET", "/api/gibtsnicht", nil, nil)
	if rec.Code != 404 || !strings.Contains(rec.Body.String(), `"error"`) {
		t.Fatalf("unbekannter Endpunkt: %d %s", rec.Code, rec.Body)
	}
}

func TestCarsRequireLogin(t *testing.T) {
	if rec := httpxtest.Call(t, newServer(t), "GET", "/api/cars", nil, nil); rec.Code != 401 {
		t.Fatalf("ohne Login: %d", rec.Code)
	}
}

func TestCarFlow(t *testing.T) {
	h := newServer(t)
	a := register(t, h, "a@example.org")
	b := register(t, h, "b@example.org")

	opts := httpxtest.Call(t, h, "GET", "/api/cars/options", nil, a)
	if opts.Code != 200 || !strings.Contains(opts.Body.String(), "Diesel") {
		t.Fatalf("options: %d %s", opts.Code, opts.Body)
	}

	cr := httpxtest.Call(t, h, "POST", "/api/cars",
		map[string]any{"manufacturer": "Toyota", "model": "Celica", "year": 1991, "fuel": "Benzin"}, a)
	if cr.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", cr.Code, cr.Body)
	}
	var car struct {
		ID      int64  `json:"id"`
		OdoUnit string `json:"odoUnit"`
	}
	json.Unmarshal(cr.Body.Bytes(), &car)
	if car.ID == 0 || car.OdoUnit != "km" {
		t.Fatalf("create Body: %s", cr.Body)
	}
	path := fmt.Sprintf("/api/cars/%d", car.ID)

	var list []map[string]any
	json.Unmarshal(httpxtest.Call(t, h, "GET", "/api/cars", nil, a).Body.Bytes(), &list)
	if len(list) != 1 {
		t.Fatalf("Liste: %v", list)
	}
	if body := httpxtest.Call(t, h, "GET", "/api/cars", nil, b).Body.String(); strings.TrimSpace(body) != "[]" {
		t.Fatalf("fremde Liste: %s", body)
	}

	upd := httpxtest.Call(t, h, "PUT", path, map[string]any{"manufacturer": "Toyota", "model": "Celica GT", "year": 1991}, a)
	if upd.Code != 200 || !strings.Contains(upd.Body.String(), "Celica GT") {
		t.Fatalf("update: %d %s", upd.Code, upd.Body)
	}
	if bad := httpxtest.Call(t, h, "PUT", path, map[string]any{"manufacturer": "Toyota"}, a); bad.Code != 400 {
		t.Fatalf("update ohne Modell: %d", bad.Code)
	}
	if unknown := httpxtest.Call(t, h, "PUT", path, map[string]any{"manufacturer": "T", "model": "C", "foo": 1}, a); unknown.Code != 400 {
		t.Fatalf("unbekanntes Feld: %d", unknown.Code)
	}

	if rec := httpxtest.Call(t, h, "GET", path, nil, b); rec.Code != 404 {
		t.Fatalf("fremdes Fahrzeug lesen: %d", rec.Code)
	}
	if rec := httpxtest.Call(t, h, "DELETE", path, nil, b); rec.Code != 404 {
		t.Fatalf("fremdes Fahrzeug löschen: %d", rec.Code)
	}
	if rec := httpxtest.Call(t, h, "DELETE", path, nil, a); rec.Code != http.StatusNoContent {
		t.Fatalf("löschen: %d", rec.Code)
	}
	if rec := httpxtest.Call(t, h, "GET", path, nil, a); rec.Code != 404 {
		t.Fatalf("nach Löschen: %d", rec.Code)
	}
}
```

- [ ] **Step 2: Test laufen lassen**

Run: `go test ./internal/server/`
Expected: FAIL, `undefined: New`

- [ ] **Step 3: Fahrzeug-Handler** – `internal/cars/handler.go`

```go
package cars

import (
	"net/http"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/auth"
	"github.com/TigerKnight555/Pistonary/internal/httpx"
)

type Handler struct{ Store *Store }

func (h *Handler) Routes(mux *http.ServeMux, require func(http.Handler) http.Handler) {
	mux.Handle("GET /api/cars", require(http.HandlerFunc(h.list)))
	mux.Handle("GET /api/cars/options", require(http.HandlerFunc(h.options)))
	mux.Handle("POST /api/cars", require(http.HandlerFunc(h.create)))
	mux.Handle("GET /api/cars/{id}", require(http.HandlerFunc(h.get)))
	mux.Handle("PUT /api/cars/{id}", require(http.HandlerFunc(h.update)))
	mux.Handle("DELETE /api/cars/{id}", require(http.HandlerFunc(h.remove)))
}

func userID(r *http.Request) int64 {
	u, _ := auth.UserFrom(r.Context())
	return u.ID
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	cars, err := h.Store.List(r.Context(), userID(r))
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, cars)
}

func (h *Handler) options(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string][]string{"fuels": Fuels, "transmissions": Transmissions})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in Input
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	c, err := h.Store.Create(r.Context(), userID(r), in)
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, c)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.WriteAppError(w, apperr.ErrNotFound)
		return
	}
	c, err := h.Store.Get(r.Context(), userID(r), id)
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, c)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.WriteAppError(w, apperr.ErrNotFound)
		return
	}
	var in Input
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	c, err := h.Store.Update(r.Context(), userID(r), id, in)
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, c)
}

func (h *Handler) remove(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.WriteAppError(w, apperr.ErrNotFound)
		return
	}
	if err := h.Store.Delete(r.Context(), userID(r), id); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
```

- [ ] **Step 4: Server** – `internal/server/server.go`

```go
// Package server verdrahtet alle Fachpakete zu einem HTTP-Handler.
package server

import (
	"io/fs"
	"net/http"

	"github.com/TigerKnight555/Pistonary/internal/auth"
	"github.com/TigerKnight555/Pistonary/internal/cars"
	"github.com/TigerKnight555/Pistonary/internal/config"
	"github.com/TigerKnight555/Pistonary/internal/httpx"
	"github.com/TigerKnight555/Pistonary/internal/storage"
)

type Deps struct {
	DB       *storage.DB
	Config   config.Config
	Frontend fs.FS // gebaute SPA; nil in Tests
}

// New baut den kompletten Handler. Neue Fachbereiche registrieren hier ihre Routen.
func New(d Deps) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := d.DB.PingContext(r.Context()); err != nil {
			httpx.WriteError(w, http.StatusServiceUnavailable, "Datenbank nicht erreichbar.")
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	authH := &auth.Handler{
		Store:         auth.NewStore(d.DB.DB),
		AllowSignup:   d.Config.AllowSignup,
		SecureCookies: d.Config.SecureCookies,
	}
	authH.Routes(mux)
	(&cars.Handler{Store: cars.NewStore(d.DB.DB)}).Routes(mux, authH.Require)

	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, http.StatusNotFound, "Unbekannter Endpunkt.")
	})
	if d.Frontend != nil {
		// Die SPA nutzt Hash-Routing (#/garage), daher reicht ein Dateiserver.
		mux.Handle("/", http.FileServerFS(d.Frontend))
	}
	return httpx.JSONOnly(mux)
}
```

- [ ] **Step 5: Tests laufen lassen**

Run: `go test ./internal/...`
Expected: alle Pakete `ok`

- [ ] **Step 6: Frontend-Einbettung** – `web/dist/.gitkeep` (leere Datei) und `web/embed.go`

```powershell
New-Item -ItemType Directory -Force web\dist | Out-Null
New-Item -ItemType File web\dist\.gitkeep | Out-Null
```

```go
// Package web bettet den Vite-Build (web/dist) ins Binary ein.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// Dist liefert den Inhalt von web/dist. Vor dem ersten `npm run build`
// enthält er nur .gitkeep.
func Dist() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	return sub
}
```

- [ ] **Step 7: Programmstart** – `cmd/pistonary/main.go`

```go
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/auth"
	"github.com/TigerKnight555/Pistonary/internal/config"
	"github.com/TigerKnight555/Pistonary/internal/server"
	"github.com/TigerKnight555/Pistonary/internal/storage"
	"github.com/TigerKnight555/Pistonary/web"
)

// version wird beim Docker-Build per -ldflags gesetzt.
var version = "dev"

func main() {
	cfg := config.FromEnv(os.Getenv)
	if err := os.MkdirAll(cfg.DataDir, 0o750); err != nil {
		log.Fatalf("Datenverzeichnis %s: %v", cfg.DataDir, err)
	}
	db, err := storage.Open(filepath.Join(cfg.DataDir, "pistonary.db"))
	if err != nil {
		log.Fatalf("Datenbank: %v", err)
	}
	defer db.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := auth.NewStore(db.DB).PruneSessions(ctx); err != nil {
		log.Printf("abgelaufene Sessions aufräumen: %v", err)
	}

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           server.New(server.Deps{DB: db, Config: cfg, Frontend: web.Dist()}),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	log.Printf("Pistonary %s läuft auf %s (Daten: %s)", version, cfg.Addr, cfg.DataDir)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
```

- [ ] **Step 8: Bauen und kurz starten**

Run:
```powershell
go vet ./...
go build -o pistonary.exe ./cmd/pistonary
$env:PISTONARY_DATA_DIR = "$env:TEMP\pistonary-dev"; Start-Process -NoNewWindow .\pistonary.exe; Start-Sleep 1; Invoke-RestMethod http://localhost:8080/healthz; Stop-Process -Name pistonary
```
Expected: `go vet` ohne Ausgabe, Log `Pistonary dev läuft auf :8080`, Antwort `status : ok`.

- [ ] **Step 9: Commit**

```powershell
git add -A
git commit -m "feat: Fahrzeug-API, Server-Wiring und Programmstart mit eingebettetem Frontend"
```

---

### Task 7: Frontend-Grundgerüst und Login

**Files:**
- Create: `web/package.json`, `web/vite.config.js`, `web/index.html`, `web/src/main.js`, `web/src/App.svelte`, `web/src/styles/app.css`, `web/src/lib/api.js`, `web/src/lib/router.svelte.js`, `web/src/lib/icons.js`, `web/src/lib/format.js`, `web/src/lib/format.test.js`, `web/src/components/Layout.svelte`, `web/src/components/PageHead.svelte`, `web/src/views/Login.svelte`, `web/src/views/Garage.svelte` (Platzhalter, wird in Task 8 ersetzt)

**Interfaces:**
- Consumes: `/api/auth/*`
- Produces:
  - `api.get(url)`, `api.post(url, body?)`, `api.put(url, body)`, `api.del(url)` → Promise mit JSON; Fehler als `ApiError{status, message}`
  - `route.path` (reaktiv, z. B. `/garage`), `go(path)`
  - `ICON.garage`, `ICON.car`, `LOGO` (SVG-Strings)
  - `format.js`: `MI`, `num(n, d=0)`, `eur(cents)`, `parseDecimal(v)`, `toCents(v)`, `ps2kw(ps)`, `kw2ps(kw)`, `kmToOdo(km, unit)`, `odoToKm(v, unit, oldKm=null)`, `powerText(car)`, `fuelColor(fuel)`
  - `Layout` (Props `user`, `onLogout`, Snippet `children`), `PageHead` (Props `title`, `sub`, Snippet `children`)

- [ ] **Step 1: `web/package.json`**

```json
{
  "name": "pistonary-web",
  "private": true,
  "version": "2.0.0",
  "type": "module",
  "scripts": {
    "dev": "vite",
    "build": "vite build && node -e \"require('fs').writeFileSync('dist/.gitkeep','')\"",
    "test": "node --test \"src/lib/*.test.js\""
  }
}
```

- [ ] **Step 2: Abhängigkeiten installieren**

```powershell
cd web
npm install -D vite@^6 svelte@^5 @sveltejs/vite-plugin-svelte@^5
npm install @fontsource/barlow-semi-condensed @fontsource/source-sans-3
cd ..
```
Expected: `web/package-lock.json` entsteht, keine Fehler.

- [ ] **Step 3: Failing Tests für Formatierung** – `web/src/lib/format.test.js`

```js
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { eur, num, parseDecimal, toCents, ps2kw, kw2ps, kmToOdo, odoToKm, powerText, fuelColor } from './format.js';

test('eur formatiert Cent-Beträge deutsch', () => {
  assert.equal(eur(123450), '1.234,50 €');
  assert.equal(eur(null), '0,00 €');
});

test('num', () => {
  assert.equal(num(1234.5, 1), '1.234,5');
  assert.equal(num(null), '–');
});

test('parseDecimal akzeptiert Komma und Zahlen', () => {
  assert.equal(parseDecimal('12,5'), 12.5);
  assert.equal(parseDecimal(7), 7);
  assert.equal(parseDecimal(''), null);
  assert.equal(parseDecimal(null), null);
  assert.equal(parseDecimal('abc'), null);
});

test('toCents rundet auf ganze Cent', () => {
  assert.equal(toCents('19,99'), 1999);
  assert.equal(toCents(''), null);
});

test('PS und kW', () => {
  assert.equal(ps2kw(132), 97);
  assert.equal(kw2ps(97), 132);
});

test('Tacho in Meilen wird exakt in km gespeichert', () => {
  assert.equal(kmToOdo(160934.4, 'mi'), 100000);
  assert.equal(kmToOdo(1234.567, 'km'), 1234.57);
  assert.equal(kmToOdo(null, 'km'), null);
  assert.ok(Math.abs(odoToKm(100000, 'mi') - 160934.4) < 1e-6);
  assert.equal(odoToKm(null, 'mi'), null);
});

test('unveränderter Tachowert behält den alten km-Wert (keine Rundungsdrift)', () => {
  const old = 12345.678;
  assert.equal(odoToKm(kmToOdo(old, 'mi'), 'mi', old), old);
  assert.notEqual(odoToKm(9999, 'mi', old), old);
});

test('powerText und fuelColor', () => {
  assert.equal(powerText({ powerPs: 132, powerUnit: 'PS' }), '132 PS');
  assert.equal(powerText({ powerPs: 132, powerUnit: 'kW' }), '97 kW');
  assert.equal(powerText({ powerPs: null, powerUnit: 'PS' }), '–');
  assert.equal(fuelColor('Diesel'), 'var(--muted)');
  assert.equal(fuelColor('Wasserstoff'), 'var(--text)');
});
```

- [ ] **Step 4: Test laufen lassen**

Run: `cd web; npm test; cd ..`
Expected: FAIL, `Cannot find module ... format.js`

- [ ] **Step 5: Implementierung** – `web/src/lib/format.js`

```js
// Formatierung und Einheiten. Gespeichert wird immer in km, Cent und PS.
export const MI = 1.609344;

const nfCache = {};
const nf = d => (nfCache[d] ??= new Intl.NumberFormat('de-DE', { minimumFractionDigits: d, maximumFractionDigits: d }));
export const num = (n, d = 0) => (n == null || Number.isNaN(n) ? '–' : nf(d).format(n));

const eurF = new Intl.NumberFormat('de-DE', { style: 'currency', currency: 'EUR' });
export const eur = cents => eurF.format((cents ?? 0) / 100);

export function parseDecimal(v) {
  if (v == null || v === '') return null;
  const n = parseFloat(String(v).replace(',', '.'));
  return Number.isNaN(n) ? null : n;
}

export const toCents = v => {
  const n = parseDecimal(v);
  return n == null ? null : Math.round(n * 100);
};

export const ps2kw = p => Math.round(p * 0.73549875);
export const kw2ps = k => Math.round(k * 1.35962);

const round2 = x => Math.round(x * 100) / 100;

// km -> Anzeige in der Tacho-Einheit des Fahrzeugs (2 Nachkommastellen)
export const kmToOdo = (km, unit) => (km == null ? null : round2(unit === 'mi' ? km / MI : km));

// Anzeige -> km. Ist der Wert unverändert, bleibt der alte km-Wert erhalten
// (sonst würde jede Speicherung eines Meilen-Tachos den Wert verschieben).
export function odoToKm(v, unit, oldKm = null) {
  if (v == null) return null;
  if (oldKm != null && kmToOdo(oldKm, unit) === v) return oldKm;
  return unit === 'mi' ? v * MI : v;
}

export function powerText(car) {
  if (car.powerPs == null) return '–';
  return car.powerUnit === 'kW' ? `${num(ps2kw(car.powerPs))} kW` : `${num(car.powerPs)} PS`;
}

const FUEL_COLORS = { Benzin: 'var(--brand-2)', Diesel: 'var(--muted)', Elektro: 'var(--brand-3)', Hybrid: 'var(--brand)' };
export const fuelColor = f => FUEL_COLORS[f] ?? 'var(--text)';
```

- [ ] **Step 6: Test laufen lassen**

Run: `cd web; npm test; cd ..`
Expected: alle Tests `ok`, `# fail 0`

- [ ] **Step 7: CSS aus dem Prototyp übernehmen**

Zeilen 7–225 von `prototype/pistonary.html` (Inhalt des `<style>`-Blocks) unverändert nach `web/src/styles/app.css` kopieren:

```powershell
New-Item -ItemType Directory -Force web\src\styles | Out-Null
$l = Get-Content prototype\pistonary.html -Encoding utf8
[IO.File]::WriteAllLines((Join-Path (Resolve-Path web\src\styles) 'app.css'), $l[6..224])
```
Expected: `web/src/styles/app.css` beginnt mit `/* Layout: Werkstatt-Logbuch.` und endet vor `</style>`.

- [ ] **Step 8: Vite-Konfiguration und Einstieg**

`web/vite.config.js`:
```js
import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

export default defineConfig({
  plugins: [svelte()],
  // Im Dev-Modus läuft das Go-Backend separat auf :8080.
  server: { proxy: { '/api': 'http://localhost:8080' } },
  build: { outDir: 'dist', emptyOutDir: true },
});
```

`web/index.html`:
```html
<!doctype html>
<html lang="de">
  <head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <title>Pistonary</title>
    <link rel="icon" href="/favicon-light.png" media="(prefers-color-scheme: light)">
    <link rel="icon" href="/favicon-dark.png" media="(prefers-color-scheme: dark)">
  </head>
  <body>
    <div id="app"></div>
    <script type="module" src="/src/main.js"></script>
  </body>
</html>
```

`web/src/main.js`:
```js
import '@fontsource/barlow-semi-condensed/500.css';
import '@fontsource/barlow-semi-condensed/600.css';
import '@fontsource/barlow-semi-condensed/700.css';
import '@fontsource/source-sans-3/400.css';
import '@fontsource/source-sans-3/600.css';
import './styles/app.css';
import { mount } from 'svelte';
import App from './App.svelte';

mount(App, { target: document.getElementById('app') });
```

- [ ] **Step 9: Bibliotheken** – `web/src/lib/api.js`, `web/src/lib/router.svelte.js`, `web/src/lib/icons.js`

`web/src/lib/api.js`:
```js
export class ApiError extends Error {
  constructor(status, message) {
    super(message);
    this.status = status;
  }
}

// Alle Requests senden JSON; das Backend verlangt den Content-Type für
// schreibende Requests (CSRF-Schutz).
async function request(method, url, body) {
  const res = await fetch(url, {
    method,
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const data = res.status === 204 ? null : await res.json().catch(() => null);
  if (!res.ok) throw new ApiError(res.status, data?.error || res.statusText);
  return data;
}

export const api = {
  get: url => request('GET', url),
  post: (url, body = {}) => request('POST', url, body),
  put: (url, body) => request('PUT', url, body),
  del: url => request('DELETE', url),
};
```

`web/src/lib/router.svelte.js`:
```js
// Minimaler Hash-Router: #/garage, #/cars/12. Kein Server-Fallback nötig.
let path = $state(location.hash.slice(1) || '/');
window.addEventListener('hashchange', () => {
  path = location.hash.slice(1) || '/';
});

export const route = {
  get path() {
    return path;
  },
};

export function go(p) {
  location.hash = p;
}
```

`web/src/lib/icons.js` (SVGs aus `ICON`/`LOGO` des Prototyps):
```js
export const ICON = {
  garage: '<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M3 10l9-6 9 6v10H3z"/><path d="M7 20v-6h10v6"/></svg>',
  car: '<svg width="48" height="48" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5"><path d="M3 13l2-5a2 2 0 0 1 1.9-1.3h10.2A2 2 0 0 1 19 8l2 5v4h-2"/><path d="M5 17H3v-4h18"/><circle cx="7.5" cy="17" r="2"/><circle cx="16.5" cy="17" r="2"/></svg>',
};

export const LOGO = '<svg width="28" height="28" viewBox="0 0 32 32"><circle cx="16" cy="16" r="14" fill="none" stroke="var(--brand)" stroke-width="3"/><rect x="11" y="7" width="10" height="12" rx="2" fill="var(--brand)"/><rect x="14.5" y="19" width="3" height="7" fill="var(--brand-2)"/></svg>';
```

- [ ] **Step 10: Komponenten** – `web/src/components/Layout.svelte`, `web/src/components/PageHead.svelte`

`web/src/components/Layout.svelte`:
```svelte
<script>
  import { route, go } from '../lib/router.svelte.js';
  import { ICON, LOGO } from '../lib/icons.js';

  let { user, onLogout, children } = $props();

  // Weitere Bereiche (Dashboard, Wartung, Verwalten, Einstellungen) kommen in ihren Phasen dazu.
  const nav = [{ path: '/garage', label: 'Garage', icon: ICON.garage, also: ['/cars'] }];

  const section = $derived('/' + (route.path.split('/')[1] || ''));
  const isCurrent = item => section === item.path || item.also.includes(section);
</script>

<div class="shell">
  <nav class="nav" aria-label="Hauptnavigation">
    <div class="brandmark">{@html LOGO}Pistonary</div>
    {#each nav as item (item.path)}
      <button onclick={() => go(item.path)} aria-current={isCurrent(item) ? 'page' : undefined}>
        {@html item.icon}<span>{item.label}</span>
      </button>
    {/each}
    <div class="spacer"></div>
    <div class="who">
      Angemeldet als <strong>{user.name}</strong><br>
      <button class="btn ghost small" style="padding:4px 0;min-height:0" onclick={onLogout}>Abmelden</button>
    </div>
  </nav>
  <main class="main"><div class="wrap">{@render children()}</div></main>
</div>
```

`web/src/components/PageHead.svelte`:
```svelte
<script>
  let { title, sub = '', children } = $props();
</script>

<div class="pagehead">
  <div>
    <h1>{title}</h1>
    {#if sub}<div class="muted">{sub}</div>{/if}
  </div>
  <div class="row">{@render children?.()}</div>
</div>
```

- [ ] **Step 11: Login** – `web/src/views/Login.svelte`

```svelte
<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { LOGO } from '../lib/icons.js';

  let { onLogin } = $props();

  let tab = $state('in');
  let name = $state('');
  let email = $state('');
  let password = $state('');
  let error = $state('');
  let busy = $state(false);
  let allowSignup = $state(false);

  onMount(async () => {
    try {
      allowSignup = (await api.get('/api/auth/config')).allowSignup;
    } catch {
      allowSignup = false;
    }
  });

  async function submit(e) {
    e.preventDefault();
    error = '';
    busy = true;
    try {
      const user = tab === 'reg'
        ? await api.post('/api/auth/register', { name, email, password })
        : await api.post('/api/auth/login', { email, password });
      onLogin(user);
    } catch (err) {
      error = err.message;
    } finally {
      busy = false;
    }
  }
</script>

<div class="login">
  <div class="card">
    <div class="brandmark" style="padding:0">{@html LOGO}<span>Pistonary</span></div>
    {#if allowSignup}
      <div class="tabs" role="tablist">
        <button role="tab" aria-selected={tab === 'in'} onclick={() => (tab = 'in')}>Anmelden</button>
        <button role="tab" aria-selected={tab === 'reg'} onclick={() => (tab = 'reg')}>Registrieren</button>
      </div>
    {/if}
    <form class="fgrid" style="grid-template-columns:1fr" novalidate onsubmit={submit}>
      {#if tab === 'reg'}
        <label class="f"><span class="req">Name</span><input bind:value={name} type="text" autocomplete="name"></label>
      {/if}
      <label class="f"><span class="req">E-Mail</span><input bind:value={email} type="email" autocomplete="username"></label>
      <label class="f">
        <span class="req">Passwort</span>
        <input bind:value={password} type="password" autocomplete={tab === 'reg' ? 'new-password' : 'current-password'}>
        {#if tab === 'reg'}<span class="small muted" style="font-weight:400">Mindestens 8 Zeichen</span>{/if}
      </label>
      <div class="errline">{error}</div>
      <button class="btn primary" type="submit" disabled={busy}>{tab === 'reg' ? 'Konto anlegen' : 'Anmelden'}</button>
    </form>
  </div>
</div>
```

- [ ] **Step 12: Garage-Platzhalter und App** – `web/src/views/Garage.svelte`, `web/src/App.svelte`

`web/src/views/Garage.svelte` (wird in Task 8 ersetzt):
```svelte
<script>
  import PageHead from '../components/PageHead.svelte';
</script>

<PageHead title="Meine Garage" />
```

`web/src/App.svelte`:
```svelte
<script>
  import { onMount } from 'svelte';
  import { api } from './lib/api.js';
  import { go } from './lib/router.svelte.js';
  import Layout from './components/Layout.svelte';
  import Login from './views/Login.svelte';
  import Garage from './views/Garage.svelte';

  let user = $state(null);
  let loading = $state(true);

  onMount(async () => {
    try {
      user = await api.get('/api/auth/me');
    } catch {
      user = null;
    }
    loading = false;
  });

  function loggedIn(u) {
    user = u;
    go('/garage');
  }

  async function logout() {
    await api.post('/api/auth/logout');
    user = null;
  }
</script>

{#if loading}
  <div class="login"><p class="muted">Pistonary wird geladen …</p></div>
{:else if !user}
  <Login onLogin={loggedIn} />
{:else}
  <Layout {user} onLogout={logout}>
    <Garage />
  </Layout>
{/if}
```

- [ ] **Step 13: Bauen und im Browser prüfen**

```powershell
cd web; npm run build; cd ..
go build -o pistonary.exe ./cmd/pistonary
$env:PISTONARY_DATA_DIR = "$env:TEMP\pistonary-dev"; .\pistonary.exe
```
Im Browser `http://localhost:8080` öffnen.
Expected: Login-Karte im Prototyp-Stil (Schriften Barlow/Source Sans, keine Requests an fonts.googleapis.com im Netzwerk-Tab). „Registrieren" mit `test@example.org` / `geheim123` → Navigation links mit „Garage", Kopf „Meine Garage". Abmelden → zurück zum Login. Neu laden nach Login → bleibt angemeldet. Danach Server mit Strg+C beenden.

- [ ] **Step 14: Commit**

```powershell
git add -A
git commit -m "feat(web): Svelte-Grundgerüst mit Prototyp-Stil, lokalen Schriften und Login"
```

---

### Task 8: Garage und Fahrzeugformular

**Files:**
- Create: `web/src/lib/carform.js`, `web/src/lib/carform.test.js`, `web/src/views/CarForm.svelte`
- Modify: `web/src/views/Garage.svelte` (ersetzen), `web/src/App.svelte` (Routing)

**Interfaces:**
- Consumes: `/api/cars*` (Task 6), `format.js`, `api`, `go`, `PageHead`, `ICON` (Task 7)
- Produces: `carform.js`: `emptyForm(year)`, `toForm(car)`, `toInput(form, car = null)`; Routen `#/garage`, `#/cars/new`, `#/cars/{id}`

- [ ] **Step 1: Failing Tests** – `web/src/lib/carform.test.js`

```js
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { emptyForm, toForm, toInput } from './carform.js';

const car = {
  id: 1, ownerId: 2, createdAt: '2026-11-28 10:00:00',
  manufacturer: 'Toyota', model: 'Celica', year: 1991, powerPs: 132, powerUnit: 'PS',
  fuel: 'Benzin', transmission: 'Automatik', engineCcm: null, mileageKm: 12345.678, odoUnit: 'mi',
  plate: '', notes: '', taxCents: 18000, insuranceCents: null, purchaseDate: null, purchasePriceCents: null,
};

test('emptyForm hat sinnvolle Vorgaben', () => {
  const f = emptyForm(2026);
  assert.equal(f.year, '2026');
  assert.equal(f.fuel, 'Benzin');
  assert.equal(f.odoUnit, 'km');
});

test('toInput ohne Fahrzeug wandelt Zahlen und kW um', () => {
  const f = { ...emptyForm(2020), manufacturer: ' Toyota ', model: 'Celica', power: '97', powerUnit: 'kW', engineCcm: '1998' };
  const i = toInput(f);
  assert.equal(i.manufacturer, 'Toyota');
  assert.equal(i.year, 2020);
  assert.equal(i.powerPs, 132);
  assert.equal(i.powerUnit, 'kW');
  assert.equal(i.engineCcm, 1998);
  assert.equal(i.mileageKm, null);
  assert.equal(i.purchaseDate, null);
});

test('toForm zeigt Leistung und Tacho in der gewählten Einheit', () => {
  const f = toForm({ ...car, powerUnit: 'kW' });
  assert.equal(f.power, 97);
  assert.equal(f.mileage, 7671.27);
});

test('toInput behält nicht angezeigte Felder und entfernt Metadaten', () => {
  const i = toInput(toForm(car), car);
  assert.equal(i.id, undefined);
  assert.equal(i.ownerId, undefined);
  assert.equal(i.createdAt, undefined);
  assert.equal(i.taxCents, 18000);
  assert.equal(i.mileageKm, 12345.678);
  assert.equal(i.powerPs, 132);
});
```

- [ ] **Step 2: Test laufen lassen**

Run: `cd web; npm test; cd ..`
Expected: FAIL, `Cannot find module ... carform.js`

- [ ] **Step 3: Implementierung** – `web/src/lib/carform.js`

```js
// Umwandlung zwischen Formularwerten (Strings, Anzeige-Einheiten) und API-Daten.
import { parseDecimal, ps2kw, kw2ps, kmToOdo, odoToKm } from './format.js';

export function emptyForm(year = new Date().getFullYear()) {
  return {
    manufacturer: '', model: '', year: String(year), plate: '', power: '', powerUnit: 'PS',
    engineCcm: '', fuel: 'Benzin', transmission: 'Manuell', purchaseDate: '', odoUnit: 'km',
    mileage: '', notes: '',
  };
}

export function toForm(car) {
  return {
    manufacturer: car.manufacturer,
    model: car.model,
    year: car.year ?? '',
    plate: car.plate,
    power: car.powerPs == null ? '' : car.powerUnit === 'kW' ? ps2kw(car.powerPs) : car.powerPs,
    powerUnit: car.powerUnit,
    engineCcm: car.engineCcm ?? '',
    fuel: car.fuel,
    transmission: car.transmission,
    purchaseDate: car.purchaseDate ?? '',
    odoUnit: car.odoUnit,
    mileage: kmToOdo(car.mileageKm, car.odoUnit) ?? '',
    notes: car.notes,
  };
}

const int = v => {
  const n = parseDecimal(v);
  return n == null ? null : Math.round(n);
};

// car: geladenes Fahrzeug beim Bearbeiten. Felder, die das Formular nicht
// zeigt (z. B. Steuer), werden unverändert mitgeschickt.
export function toInput(form, car = null) {
  let base = {};
  if (car) {
    const { id, ownerId, createdAt, ...rest } = car;
    base = rest;
  }
  const power = parseDecimal(form.power);
  return {
    ...base,
    manufacturer: String(form.manufacturer).trim(),
    model: String(form.model).trim(),
    year: int(form.year),
    plate: String(form.plate).trim(),
    powerPs: power == null ? null : form.powerUnit === 'kW' ? kw2ps(power) : Math.round(power),
    powerUnit: form.powerUnit,
    engineCcm: int(form.engineCcm),
    fuel: form.fuel,
    transmission: form.transmission,
    purchaseDate: form.purchaseDate || null,
    odoUnit: form.odoUnit,
    mileageKm: odoToKm(parseDecimal(form.mileage), form.odoUnit, car?.mileageKm ?? null),
    notes: form.notes,
  };
}
```

- [ ] **Step 4: Test laufen lassen**

Run: `cd web; npm test; cd ..`
Expected: alle Tests `ok`, `# fail 0`

- [ ] **Step 5: Garage** – `web/src/views/Garage.svelte` (ersetzen)

```svelte
<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { go } from '../lib/router.svelte.js';
  import { ICON } from '../lib/icons.js';
  import { powerText, fuelColor } from '../lib/format.js';
  import PageHead from '../components/PageHead.svelte';

  let cars = $state([]);
  let error = $state('');

  onMount(async () => {
    try {
      cars = await api.get('/api/cars');
    } catch (e) {
      error = e.message;
    }
  });
</script>

<PageHead title="Meine Garage" sub={`${cars.length} ${cars.length === 1 ? 'Fahrzeug' : 'Fahrzeuge'}`} />
{#if error}<div class="errline">{error}</div>{/if}
<div class="cars">
  {#each cars as c (c.id)}
    <button class="carbox" onclick={() => go(`/cars/${c.id}`)}>
      <div class="carimg" aria-hidden="true">{@html ICON.car}</div>
      <div>
        <h3>{c.manufacturer} {c.model}</h3>
        {#if c.plate}<span class="plate" style="margin-top:6px">{c.plate}</span>{/if}
      </div>
      <div class="row">
        <span class="chip">{c.year ?? '–'}</span>
        <span class="chip">{powerText(c)}</span>
        {#if c.fuel}<span class="chip" style="color:{fuelColor(c.fuel)}">{c.fuel}</span>{/if}
      </div>
    </button>
  {/each}
  <button class="carbox add" onclick={() => go('/cars/new')}>+ Fahrzeug hinzufügen</button>
</div>
```

- [ ] **Step 6: Fahrzeugformular** – `web/src/views/CarForm.svelte`

```svelte
<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { go } from '../lib/router.svelte.js';
  import { parseDecimal, ps2kw, kw2ps, MI } from '../lib/format.js';
  import { emptyForm, toForm, toInput } from '../lib/carform.js';
  import PageHead from '../components/PageHead.svelte';

  let { id } = $props(); // 'new' oder ID als String
  const isNew = $derived(id === 'new');

  let options = $state({ fuels: [], transmissions: [] });
  let f = $state(emptyForm());
  let car = null; // geladener Datensatz beim Bearbeiten
  let error = $state('');
  let busy = $state(false);

  onMount(async () => {
    try {
      options = await api.get('/api/cars/options');
      if (!isNew) {
        car = await api.get(`/api/cars/${id}`);
        f = toForm(car);
      }
    } catch (e) {
      error = e.message;
    }
  });

  function changePowerUnit(e) {
    const unit = e.currentTarget.value;
    const v = parseDecimal(f.power);
    if (v != null && unit !== f.powerUnit) f.power = unit === 'kW' ? ps2kw(v) : kw2ps(v);
    f.powerUnit = unit;
  }

  function changeOdoUnit(e) {
    const unit = e.currentTarget.value;
    const v = parseDecimal(f.mileage);
    if (v != null && unit !== f.odoUnit) f.mileage = Math.round((unit === 'mi' ? v / MI : v * MI) * 100) / 100;
    f.odoUnit = unit;
  }

  async function save(e) {
    e.preventDefault();
    error = '';
    busy = true;
    try {
      const input = toInput(f, car);
      if (isNew) await api.post('/api/cars', input);
      else await api.put(`/api/cars/${id}`, input);
      go('/garage');
    } catch (err) {
      error = err.message;
    } finally {
      busy = false;
    }
  }

  async function remove() {
    const answer = prompt(`${f.manufacturer} ${f.model} wird endgültig gelöscht. Zur Bestätigung LÖSCHEN eingeben.`);
    if (answer !== 'LÖSCHEN') return;
    try {
      await api.del(`/api/cars/${id}`);
      go('/garage');
    } catch (err) {
      error = err.message;
    }
  }
</script>

<PageHead title={isNew ? 'Fahrzeug anlegen' : `${f.manufacturer} ${f.model}`}>
  <button class="btn" type="button" onclick={() => go('/garage')}>Zurück</button>
</PageHead>

<form class="card" style="display:flex;flex-direction:column;gap:14px" novalidate onsubmit={save}>
  <div class="fgrid">
    <label class="f"><span class="req">Hersteller</span><input bind:value={f.manufacturer} type="text"></label>
    <label class="f"><span class="req">Modell</span><input bind:value={f.model} type="text"></label>
    <label class="f"><span>Baujahr</span><input bind:value={f.year} type="number" min="1885" max="2100"></label>
    <label class="f"><span>Kennzeichen</span><input bind:value={f.plate} type="text" placeholder="B-PS 1234"></label>
    <label class="f">
      <span>Leistung</span>
      <div class="row" style="flex-wrap:nowrap">
        <input bind:value={f.power} type="number" min="0">
        <select style="width:90px" value={f.powerUnit} onchange={changePowerUnit}>
          <option>PS</option><option>kW</option>
        </select>
      </div>
    </label>
    <label class="f"><span>Hubraum (ccm)</span><input bind:value={f.engineCcm} type="number" min="0"></label>
    <label class="f">
      <span>Kraftstoff</span>
      <select bind:value={f.fuel}>
        <option value="">–</option>
        {#each options.fuels as o}<option>{o}</option>{/each}
      </select>
    </label>
    <label class="f">
      <span>Getriebe</span>
      <select bind:value={f.transmission}>
        <option value="">–</option>
        {#each options.transmissions as o}<option>{o}</option>{/each}
      </select>
    </label>
    <label class="f"><span>Gekauft am</span><input bind:value={f.purchaseDate} type="date"></label>
    <label class="f">
      <span>Tacho zeigt</span>
      <select value={f.odoUnit} onchange={changeOdoUnit}>
        <option value="km">Kilometer</option>
        <option value="mi">Meilen (z. B. US-Modell)</option>
      </select>
    </label>
    <label class="f">
      <span>Tachostand beim Kauf ({f.odoUnit === 'mi' ? 'Meilen' : 'km'})</span>
      <input bind:value={f.mileage} type="number" min="0" step="any">
    </label>
  </div>
  <label class="f"><span>Notizen</span><textarea bind:value={f.notes}></textarea></label>
  <div class="errline">{error}</div>
  <div class="row">
    <button class="btn primary" type="submit" disabled={busy}>{isNew ? 'Fahrzeug anlegen' : 'Änderungen speichern'}</button>
    {#if !isNew}
      <button type="button" class="btn danger" style="margin-left:auto" onclick={remove}>Fahrzeug löschen</button>
    {/if}
  </div>
</form>
```

- [ ] **Step 7: Routing in App** – `web/src/App.svelte`

Imports ergänzen:
```js
  import { go, route } from './lib/router.svelte.js';
  import CarForm from './views/CarForm.svelte';
```
(die bisherige Zeile `import { go } from './lib/router.svelte.js';` ersetzen)

Nach `let loading = $state(true);` ergänzen:
```js
  const carMatch = $derived(route.path.match(/^\/cars\/(new|\d+)$/));
```

Den Layout-Block ersetzen durch:
```svelte
  <Layout {user} onLogout={logout}>
    {#if carMatch}
      {#key carMatch[1]}<CarForm id={carMatch[1]} />{/key}
    {:else}
      <Garage />
    {/if}
  </Layout>
```

- [ ] **Step 8: Bauen und im Browser prüfen**

```powershell
cd web; npm test; npm run build; cd ..
go build -o pistonary.exe ./cmd/pistonary
$env:PISTONARY_DATA_DIR = "$env:TEMP\pistonary-dev"; .\pistonary.exe
```
Im Browser `http://localhost:8080` (mit dem Konto aus Task 7 anmelden).
Expected:
1. Garage zeigt „0 Fahrzeuge" und Kachel „+ Fahrzeug hinzufügen".
2. Fahrzeug anlegen ohne Modell → Fehlermeldung „Hersteller und Modell sind Pflichtfelder."
3. Toyota Celica, 1991, 97 kW, Benzin, Tacho Meilen, 50000 → Garage zeigt Kachel mit „1991", „97 kW", „Benzin".
4. Kachel öffnen → Formular zeigt 97 kW und 50000 Meilen; ohne Änderung speichern; erneut öffnen → weiterhin exakt 50000.
5. „Fahrzeug löschen" → bei falscher Eingabe passiert nichts, bei `LÖSCHEN` zurück zur leeren Garage.
6. Fenster auf Handybreite (375 px) → Navigation unten, keine horizontale Scrollleiste.

Danach Server mit Strg+C beenden.

- [ ] **Step 9: Commit**

```powershell
git add -A
git commit -m "feat(web): Garage und Fahrzeugformular mit PS/kW- und km/mi-Umrechnung"
```

---

### Task 9: Docker, README und Abnahme

**Files:**
- Create: `Dockerfile`, `.dockerignore`, `docker-compose.yml`
- Modify: `README.md` (komplett ersetzen)

**Interfaces:**
- Consumes: alles aus Task 1–8
- Produces: Image `pistonary:latest`, Port `${PISTONARY_PORT:-3001}` → 8080, Volume `pistonary-data` → `/data`

- [ ] **Step 1: `Dockerfile`**

```dockerfile
# Stufe 1: Frontend bauen
FROM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# Stufe 2: Go-Binary bauen (ohne CGO, statisch)
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/pistonary ./cmd/pistonary

# Stufe 3: Laufzeit
FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata \
 && adduser -D -H -u 10001 pistonary \
 && mkdir /data && chown pistonary /data
COPY --from=build /out/pistonary /usr/local/bin/pistonary
USER pistonary
ENV PISTONARY_ADDR=:8080 PISTONARY_DATA_DIR=/data TZ=Europe/Berlin
EXPOSE 8080
VOLUME /data
HEALTHCHECK --interval=30s --timeout=3s CMD wget -qO- http://127.0.0.1:8080/healthz || exit 1
ENTRYPOINT ["pistonary"]
```

- [ ] **Step 2: `.dockerignore`**

```
.git
data
web/node_modules
web/dist
prototype
docs
*.exe
pistonary
```

- [ ] **Step 3: `docker-compose.yml`**

```yaml
services:
  pistonary:
    build:
      context: .
      args:
        VERSION: ${PISTONARY_VERSION:-dev}
    image: pistonary:latest
    container_name: pistonary
    ports:
      - "${PISTONARY_PORT:-3001}:8080"
    volumes:
      # Benanntes Volume: gehört automatisch dem Container-Benutzer (UID 10001).
      # Bei einem Bind-Mount vorher `sudo chown 10001 <ordner>` ausführen.
      - pistonary-data:/data
    environment:
      PISTONARY_ALLOW_SIGNUP: "${PISTONARY_ALLOW_SIGNUP:-true}"
      PISTONARY_SECURE_COOKIES: "${PISTONARY_SECURE_COOKIES:-false}"
    mem_limit: 128m
    restart: unless-stopped

volumes:
  pistonary-data:
```

- [ ] **Step 4: `README.md` ersetzen**

````markdown
# Pistonary

Fahrzeugverwaltung für den eigenen Server: Fahrzeuge, Tankbuch, Wartung und Kosten.

Version 2 ist eine Neuentwicklung auf Basis des Prototyps in `prototype/pistonary.html`.
Die alte React/Express-Version liegt unter dem Tag `v1-legacy`.

## Stand

Phase 1 von 10: Anmeldung und Fahrzeugverwaltung. Roadmap und Architektur:
[docs/specs/2026-11-28-remake-architektur.md](docs/specs/2026-11-28-remake-architektur.md).

## Installation mit Docker

```bash
git clone https://github.com/TigerKnight555/Pistonary.git
cd Pistonary
docker compose up -d --build
```

Danach `http://<server>:3001` öffnen und ein Konto registrieren.

Die Daten (SQLite-Datenbank) liegen im Docker-Volume `pistonary-data`.

### Konfiguration

Über Umgebungsvariablen, z. B. in einer `.env` neben `docker-compose.yml`:

| Variable | Standard | Bedeutung |
|---|---|---|
| `PISTONARY_PORT` | `3001` | Port auf dem Host |
| `PISTONARY_ALLOW_SIGNUP` | `true` | Registrierung neuer Konten erlauben. Nach dem Anlegen aller Konten auf `false` setzen. |
| `PISTONARY_SECURE_COOKIES` | `false` | `true`, wenn Pistonary hinter einem HTTPS-Reverse-Proxy läuft |

### Update

```bash
git pull
docker compose up -d --build
```

## Entwicklung

Voraussetzungen: Go 1.26, Node 22.

```bash
# Backend auf :8080
go run ./cmd/pistonary

# Frontend mit Hot Reload auf :5173 (leitet /api an :8080 weiter)
cd web && npm install && npm run dev
```

Tests:

```bash
go test ./...
cd web && npm test
```

## Lizenz

Siehe [LICENSE](LICENSE).
````

- [ ] **Step 5: Gesamte Testsuite und Build**

```powershell
go vet ./...
go test ./...
cd web; npm test; npm run build; cd ..
$env:CGO_ENABLED = "0"; go build -o pistonary.exe ./cmd/pistonary; Remove-Item Env:CGO_ENABLED
git status --short
```
Expected: alle Tests `ok`, Build ohne Fehler, `git status` zeigt nur die neuen Dateien aus diesem Task (kein `web/dist`-Inhalt außer `.gitkeep`, keine `.db`-Dateien).

- [ ] **Step 6: Docker-Build und Ressourcen prüfen** (in WSL oder auf dem Homeserver)

```bash
docker compose up -d --build
docker compose ps
docker image ls pistonary
curl -s http://localhost:3001/healthz
docker stats --no-stream pistonary
```
Expected: Status `healthy` (nach ~30 s), Image < 30 MB, `{"status":"ok"}`, Speicher < 40 MiB. Danach im Browser: registrieren, Fahrzeug anlegen, Container neu starten (`docker compose restart`), Fahrzeug ist noch da und man ist noch angemeldet.

- [ ] **Step 7: Commit**

```powershell
git add -A
git commit -m "build: Docker-Image (Alpine, non-root), Compose mit Volume und Speicherlimit, README v2"
```

- [ ] **Step 8: Abschluss**

Branch `feature/remake` pushen und nach `develop` mergen erst nach Rücksprache mit dem Nutzer. Den Detailplan für Phase 2 („Fahrzeug komplett") erst nach dem Deployment von Phase 1 schreiben.
