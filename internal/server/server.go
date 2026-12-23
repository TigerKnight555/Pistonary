// Package server verdrahtet alle Fachpakete zu einem HTTP-Handler.
package server

import (
	"context"
	"crypto/rand"
	"io/fs"
	"net/http"

	"github.com/TigerKnight555/Pistonary/internal/auth"
	"github.com/TigerKnight555/Pistonary/internal/backup"
	"github.com/TigerKnight555/Pistonary/internal/cars"
	"github.com/TigerKnight555/Pistonary/internal/config"
	"github.com/TigerKnight555/Pistonary/internal/costs"
	"github.com/TigerKnight555/Pistonary/internal/export"
	"github.com/TigerKnight555/Pistonary/internal/fuel"
	"github.com/TigerKnight555/Pistonary/internal/garage"
	"github.com/TigerKnight555/Pistonary/internal/httpx"
	"github.com/TigerKnight555/Pistonary/internal/logbook"
	"github.com/TigerKnight555/Pistonary/internal/maint"
	"github.com/TigerKnight555/Pistonary/internal/selfupdate"
	"github.com/TigerKnight555/Pistonary/internal/storage"
	"github.com/TigerKnight555/Pistonary/internal/system"
	"github.com/TigerKnight555/Pistonary/internal/todos"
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
	(&fuel.Handler{Store: fuelStore}).Routes(mux, authH.Require)
	(&maint.Handler{Store: maintStore}).Routes(mux, authH.Require)
	(&todos.Handler{Store: todos.NewStore(d.DB.DB, carStore, maintStore)}).Routes(mux, authH.Require)
	logStore := logbook.NewStore(d.DB.DB, carStore)
	(&logbook.Handler{Store: logStore}).Routes(mux, authH.Require)
	(&costs.Handler{Store: costs.NewStore(carStore, fuelStore, maintStore, logStore)}).Routes(mux, authH.Require)
	(&garage.Handler{Store: garage.NewStore(d.DB.DB, carStore, maintStore)}).Routes(mux, authH.Require)
	(&system.Handler{Version: d.Version, Updater: d.Updater}).Routes(mux, authH.Require, authH.RequireAdmin)

	export.Routes(mux, d.DB.DB, authH.Require)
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
		mux.Handle("/", http.FileServerFS(d.Frontend))
	}
	var h http.Handler = mux
	if d.Backup != nil {
		h = d.Backup.Guard(h)
	}
	return httpx.JSONOnly(h)
}
