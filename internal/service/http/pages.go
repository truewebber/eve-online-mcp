package httpsvc

import (
	"fmt"
	"html"
	"net/http"
	"strings"
)

const (
	headNoIndex = `<meta name=robots content="noindex, nofollow">`

	// CCP's Developer License Agreement asks every application to keep this notice.
	ccpNotice = `"EVE", "EVE Online", "CCP" and all related logos and images are trademarks or registered trademarks of CCP hf. ` +
		`Game data © CCP hf. All rights reserved. This site is not affiliated with or endorsed by CCP hf.`
)

func page(w http.ResponseWriter, title, head, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, pageTmpl, html.EscapeString(title), head, body, html.EscapeString(ccpNotice))
}

const pageTmpl = `<!doctype html><html lang=en><meta charset=utf-8>
<meta name=viewport content="width=device-width, initial-scale=1">
<title>%s</title>
%s
<style>
  :root { color-scheme: light dark; }
  body { font: 15px/1.6 system-ui, sans-serif; max-width: 44rem; margin: 4rem auto 2rem; padding: 0 1.5rem;
         min-height: calc(100vh - 6rem); min-height: calc(100dvh - 6rem); display: flex; flex-direction: column; }
  main { flex: 1; }
  h1 { font-size: 1.5rem; margin-top: 0; margin-bottom: .25rem; }
  h2 { font-size: 1rem; text-transform: uppercase; letter-spacing: .06em; opacity: .6; margin-top: 2rem; }
  ul { padding-left: 1.1rem; }
  li { margin: .3rem 0; }
  code { background: rgba(127,127,127,.18); padding: .1em .35em; border-radius: 3px; overflow-wrap: anywhere; }
  .dim { opacity: .65; }
  a:not(.btn) { color: inherit; }
  .warn { color: #c0392b; }
  .btn, button { display: inline-block; padding: .55rem 1rem; border-radius: 6px;
          background: #2b6cb0; color: #fff; text-decoration: none; border: 0; font: inherit; cursor: pointer; }
  label { display: block; margin: .8rem 0; }
  input { display: block; width: 100%%; margin-top: .25rem; padding: .45rem .55rem; font: inherit; box-sizing: border-box; }
  footer { margin-top: 3rem; font-size: .8rem; opacity: .55; }
</style>
<main>
%s
</main>
<footer>%s</footer>
`

func shortGrant(w http.ResponseWriter, missing []string) {
	var b strings.Builder
	b.WriteString("<ul>")
	for _, scope := range missing {
		b.WriteString("<li><code>")
		b.WriteString(html.EscapeString(scope))
		b.WriteString("</code></li>")
	}
	b.WriteString("</ul>")
	writePage(w, errShortGrant, b.String())
}
