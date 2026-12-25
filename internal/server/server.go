// Package server verdrahtet alle Fachpakete zu einem HTTP-Handler.
package server

import (
	"context"
	"crypto/rand"
	"io/fs"
	"net/http"
	"strings"

	"github.com/TigerKnight555/Pistonary/internal/auth"
	"github.com/TigerKnight555/Pistonary/internal/backup"
	"github.com/TigerKnight555/Pistonary/internal/cars"
	"github.com/TigerKnight555/Pistonary/internal/config"
	"github.com/TigerKnight555/Pistonary/internal/costs"
	"github.com/TigerKnight555/Pistonary/internal/export"
	"github.com/TigerKnight555/Pistonary/internal/feed"
	"github.com/TigerKnight555/Pistonary/internal/fuel"
	"github.com/TigerKnight555/Pistonary/internal/garage"
	"github.com/TigerKnight555/Pistonary/internal/httpx"
	"github.com/TigerKnight555/Pistonary/internal/logbook"
	"github.com/TigerKnight555/Pistonary/internal/mail"
	"github.com/TigerKnight555/Pistonary/internal/maint"
	"github.com/TigerKnight555/Pistonary/internal/remind"
	"github.com/TigerKnight555/Pistonary/internal/selfupdate"
	"github.com/TigerKnight555/Pistonary/internal/storage"
	"github.com/TigerKnight555/Pistonary/internal/system"
	"github.com/TigerKnight555/Pistonary/internal/todos"
	"github.com/TigerKnight555/Pistonary/internal/undo"
	"github.com/TigerKnight555/Pistonary/internal/uploads"
	"github.com/TigerKnight555/Pistonary/internal/vin"
)

type Deps struct {
	DB       *storage.DB
	Config   config.Config
	Frontend fs.FS               // gebaute SPA; nil in Tests
	Version  string              // laufende Version (ldflags)
	Updater  *selfupdate.Updater // nil = kein Selbst-Update
	Backup   *backup.Service     // nil = keine Sicherung
	VIN      vin.Client          // Nullwert = NHTSA; Tests setzen einen eigenen Server
	// Reminders sind die Discord-Erinnerungen; nil = eigener Dienst ohne Zeitplan.
	Reminders *remind.Service
	Mail      *mail.Service        // nil = eigener Dienst; Tests setzen ein eigenes Zertifikat
	Undo      *undo.Store          // nil = eigener Speicher; Tests beenden damit die Frist
	OnRoute   func(pattern string) // meldet jede Route (Test der Zugriffsrechte)
}

type recording struct {
	httpx.Router
	on func(string)
}

func (m recording) Handle(pattern string, h http.Handler) {
	m.on(pattern)
	m.Router.Handle(pattern, h)
}

func (m recording) HandleFunc(pattern string, h func(http.ResponseWriter, *http.Request)) {
	m.on(pattern)
	m.Router.HandleFunc(pattern, h)
}

// New baut den kompletten Handler. Neue Fachbereiche registrieren hier ihre Routen.
func New(d Deps) http.Handler {
	serveMux := http.NewServeMux()
	var mux httpx.Router = serveMux
	if d.OnRoute != nil {
		mux = recording{serveMux, d.OnRoute}
	}

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := d.DB.PingContext(r.Context()); err != nil {
			httpx.WriteError(w, http.StatusServiceUnavailable, "Datenbank nicht erreichbar.")
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	authH := &auth.Handler{
		Store:          auth.NewStore(d.DB.DB),
		AllowSignup:    d.Config.AllowSignup,
		SecureCookies:  d.Config.SecureCookies,
		TrustedProxies: d.Config.TrustedProxies,
	}
	carStore := cars.NewStore(d.DB.DB)
	carStore.Files = uploads.In(d.Config.DataDir)
	authH.CarAccess = func(ctx context.Context, userID, carID int64) error {
		_, err := carStore.Access(ctx, userID, carID)
		return err
	}
	authH.Store.DeleteData = carStore.DeleteOwnedBy
	authH.Routes(mux)
	(&cars.Handler{Store: carStore, VIN: d.VIN}).Routes(mux, authH.Require)
	fuelStore := fuel.NewStore(d.DB.DB, carStore)
	maintStore := maint.NewStore(d.DB.DB, carStore)
	// Löschen hinter undoable lässt sich kurz rückgängig machen.
	undoStore := d.Undo
	if undoStore == nil {
		undoStore = undo.NewStore(d.DB.DB, carStore.Files)
	}
	undoStore.Routes(mux, authH.Require)
	undoable := undoStore.Wrap(authH.Require)
	(&fuel.Handler{Store: fuelStore}).Routes(mux, undoable)
	(&maint.Handler{Store: maintStore}).Routes(mux, undoable)
	(&todos.Handler{Store: todos.NewStore(d.DB.DB, carStore, maintStore)}).Routes(mux, undoable)
	logStore := logbook.NewStore(d.DB.DB, carStore)
	(&logbook.Handler{Store: logStore}).Routes(mux, undoable)
	(&costs.Handler{Store: costs.NewStore(carStore, fuelStore, maintStore, logStore)}).Routes(mux, authH.Require)
	(&garage.Handler{Store: garage.NewStore(d.DB.DB, carStore, maintStore)}).Routes(mux, undoable)
	(&system.Handler{Version: d.Version, Updater: d.Updater}).Routes(mux, authH.Require, authH.RequireAdmin)

	export.Routes(mux, d.DB.DB, authH.Require)
	reminders := d.Reminders
	if reminders == nil {
		reminders = remind.New(d.DB.DB, remind.Options{})
	}
	reminders.Confirm = authH.Confirm
	mails := d.Mail
	if mails == nil {
		mails = mail.New(d.DB.DB, nil)
	}
	if reminders.Mail == nil { // im Betrieb schon vor dem Zeitplan gesetzt
		reminders.Mail = mails
	}
	mails.Confirm = authH.Confirm
	mails.Routes(mux, authH.RequireAdmin)
	authH.MailReady = mails.Ready
	authH.CodeSenders = []auth.CodeSender{mails.SendCode, reminders.SendCode}
	authH.TellAdmins = reminders.TellAdmins
	reminders.Routes(mux, authH.Require)
	feed.New(d.DB.DB).Routes(mux, authH.Require)
	if d.Backup != nil {
		(&backup.Handler{Service: d.Backup}).Routes(mux, authH.RequireAdmin)
	}
	// instance ändert sich mit jedem Start: daran erkennt die Oberfläche den
	// Neustart nach einer Wiederherstellung (auch ohne Sitzung).
	instance := rand.Text()
	mux.HandleFunc("GET /api/system/instance", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"instance": instance})
	})

	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, http.StatusNotFound, "Unbekannter Endpunkt.")
	})
	if d.Frontend != nil {
		// Die SPA nutzt Hash-Routing (#/garage), daher reicht ein Dateiserver.
		mux.Handle("/", frontend(d.Frontend))
	}
	var h http.Handler = serveMux
	if d.Backup != nil {
		h = d.Backup.Guard(h)
	}
	return httpx.JSONOnly(h)
}

// csp: alles kommt vom eigenen Server. Stil-Attribute nutzt die Oberfläche,
// Skripte nur als eigene Dateien.
const csp = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; " +
	"object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"

// frontend liefert die SPA. Die Dateien unter /assets/ tragen ihren Inhalt im
// Namen; alles andere (index.html, sw.js) muss der Browser stets neu prüfen,
// damit nach einem Update nichts Altes hängen bleibt.
func frontend(dist fs.FS) http.Handler {
	files := http.FileServerFS(dist)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		cache := "no-cache"
		if name, ok := strings.CutPrefix(r.URL.Path, "/assets/"); ok {
			if info, err := fs.Stat(dist, "assets/"+name); err == nil && !info.IsDir() {
				cache = "public, max-age=31536000, immutable"
			}
		}
		h.Set("Cache-Control", cache)
		if strings.HasSuffix(r.URL.Path, ".webmanifest") {
			h.Set("Content-Type", "application/manifest+json")
		}
		files.ServeHTTP(w, r)
	})
}
