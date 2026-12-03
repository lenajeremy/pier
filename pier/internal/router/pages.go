package router

import (
	"embed"
	"encoding/base64"
	"io"
	"net/http"
	"strconv"
	"strings"
)

// The pages Pier answers with itself, the stylesheet they share and the fonts
// it inlines. The fonts are Red Hat Mono and Schibsted Grotesk, both under
// the SIL Open Font License.
//
//go:embed pages/*.html pages/page.css pages/*.woff2
var pages embed.FS

// Anything that isn't a browser, like curl, scripts and health checks, gets
// one plain line instead of a page.
const (
	notFoundText    = "Nothing is deployed at this address.\n"
	unavailableText = "Application unavailable.\n"
)

var (
	// notFoundPage is for an address nothing is deployed at.
	notFoundPage = standalone("notfound.html", notFoundText)
	// unavailablePage is for a deployment whose application doesn't answer.
	unavailablePage = standalone("unavailable.html", unavailableText)
)

// retryAfter is how many seconds the unavailable page waits before it asks
// again, and what other clients are told to wait.
const retryAfter = 10

// standalone is a page with its styles and fonts inlined. It loads nothing
// from anywhere else, so it works on a server with no way out.
func standalone(name, fallback string) string {
	b, err := pages.ReadFile("pages/" + name)
	if err != nil {
		return fallback
	}
	css, err := pages.ReadFile("pages/page.css")
	if err != nil {
		return fallback
	}
	page := strings.ReplaceAll(string(b), "{{STYLE}}", string(css))
	for marker, file := range map[string]string{
		"{{MONO}}":    "pages/mono-500.woff2",
		"{{SANS400}}": "pages/sans-400.woff2",
		"{{SANS500}}": "pages/sans-500.woff2",
	} {
		font, err := pages.ReadFile(file)
		if err != nil {
			return fallback
		}
		page = strings.ReplaceAll(page, marker, base64.StdEncoding.EncodeToString(font))
	}
	return page
}

// Unavailable answers a request whose application doesn't, as the router
// does: the page for a browser, one plain line for anything else.
func Unavailable(w http.ResponseWriter, r *http.Request, status int, retry int) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Retry-After", strconv.Itoa(retry))
	kind, body := "text/plain; charset=utf-8", unavailableText
	if strings.Contains(r.Header.Get("Accept"), "text/html") {
		kind, body = "text/html; charset=utf-8", unavailablePage
	}
	h.Set("Content-Type", kind)
	w.WriteHeader(status)
	io.WriteString(w, body)
}
