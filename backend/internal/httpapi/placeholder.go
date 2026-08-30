package httpapi

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// handlePlaceholder serves a generated SVG used as a meme placeholder.
// URL format: /static/placeholder/<hexcolor>/<label>
// Example: /static/placeholder/22c55e/Success → green 400×300 with "Success".
//
// Replaces the original placehold.co seed URLs which may be geo-blocked and
// require network access from the user's phone. Self-hosted means the game is
// fully functional offline.
func (a *AppWithGame) handlePlaceholder(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/static/placeholder/")
	parts := strings.SplitN(rest, "/", 2)
	color := "94a3b8"
	label := "Meme"
	if len(parts) >= 1 && parts[0] != "" {
		color = sanitizeColor(parts[0])
	}
	if len(parts) >= 2 && parts[1] != "" {
		decoded, err := url.PathUnescape(parts[1])
		if err == nil {
			label = decoded
		} else {
			label = parts[1]
		}
	}

	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	fmt.Fprintf(w, placeholderSVG, color, escapeXML(label))
}

// placeholderSVG — %s for color (no leading #), %s for label (XML-escaped).
const placeholderSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 300" preserveAspectRatio="xMidYMid slice">
<rect width="400" height="300" fill="#%s"/>
<text x="200" y="160" font-family="ui-sans-serif,system-ui,sans-serif" font-size="28" font-weight="700" fill="#ffffff" text-anchor="middle">%s</text>
</svg>`

func sanitizeColor(c string) string {
	c = strings.TrimPrefix(c, "#")
	// Allow 3 or 6 hex chars, otherwise fall back to neutral grey.
	if len(c) != 3 && len(c) != 6 {
		return "94a3b8"
	}
	for _, r := range c {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return "94a3b8"
		}
	}
	return strings.ToLower(c)
}

func escapeXML(s string) string {
	r := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&apos;",
	)
	return r.Replace(s)
}
