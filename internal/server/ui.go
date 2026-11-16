package server

import (
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
)

const notBuiltPage = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>DriveFlix</title></head>
<body><h1>DriveFlix is running</h1>
<p>The web interface was not included in this build. Run <code>npm run build</code> in <code>web/</code> and rebuild.</p>
</body></html>`

func init() {
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")
}

// uiHandler serves the embedded single page app. Real files are served as
// is; any other path that is not under /assets falls back to index.html so
// client side routes like /title/42 work on reload. Directory listings are
// never produced.
func uiHandler(ui fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name != "" && name != "index.html" && ui != nil {
			if fi, err := fs.Stat(ui, name); err == nil && !fi.IsDir() {
				if name == "sw.js" {
					// Always check for a new service worker.
					w.Header().Set("Cache-Control", "no-cache")
				}
				if strings.HasPrefix(name, "assets/") {
					// Vite fingerprints asset names, so they never change.
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				http.ServeFileFS(w, r, ui, name)
				return
			}
			if strings.HasPrefix(name, "assets/") || path.Ext(name) != "" {
				http.NotFound(w, r)
				return
			}
		}
		serveIndex(w, r, ui)
	})
}

func serveIndex(w http.ResponseWriter, r *http.Request, ui fs.FS) {
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if ui != nil {
		if b, err := fs.ReadFile(ui, "index.html"); err == nil {
			if r.Method != http.MethodHead {
				w.Write(b)
			}
			return
		}
	}
	if r.Method != http.MethodHead {
		w.Write([]byte(notBuiltPage))
	}
}
