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
