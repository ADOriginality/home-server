// Package web embeds the built frontend (web/dist) into the DriveFlix binary.
// Run `npm run build` in this folder before `go build`; without a build the
// server falls back to a short "UI not built" page.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// Dist returns the built UI rooted at dist/.
func Dist() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // dist/ is always embedded (dist/.gitkeep keeps it present)
	}
	return sub
}
