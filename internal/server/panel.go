package server

import (
	"embed"
	"net/http"

	"github.com/dante-ernande/agent-skyscan/internal/assets"
)

//go:embed panel/index.html panel/app.css panel/app.js
var panelFS embed.FS

// panelCSP: a página só carrega o que vem do próprio agente e não pode ser embutida em outro site.
const panelCSP = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; " +
	"frame-ancestors 'none'; base-uri 'none'; form-action 'none'"

// panelFile serve o painel (GET /painel e /painel/{arquivo}).
func (s *Server) panelFile(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("file")
	var (
		body  []byte
		ctype string
	)
	switch name {
	case "", "index.html":
		body, _ = panelFS.ReadFile("panel/index.html")
		ctype = "text/html; charset=utf-8"
	case "app.css":
		body, _ = panelFS.ReadFile("panel/app.css")
		ctype = "text/css; charset=utf-8"
	case "app.js":
		body, _ = panelFS.ReadFile("panel/app.js")
		ctype = "text/javascript; charset=utf-8"
	case "icon.png":
		body, ctype = assets.IconPNG(64), "image/png"
	default:
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", ctype)
	h.Set("Content-Security-Policy", panelCSP)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")
	_, _ = w.Write(body)
}
