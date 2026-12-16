// Package kind names the web server behind a port, such as "Next.js",
// "Vite" or "nginx", from its command line and its HTTP response headers.
//
// The command line is the best clue, as a dev server is usually started by
// name ("vite", "next dev"). The headers come next, then the runtime
// ("Node.js"), then the bare process name. See Detect for the exact order.
package kind

import (
	"path/filepath"
	"regexp"
	"strings"
)

// Input is what is known about one server.
type Input struct {
	Command   string // short process name
	Args      string // full command line
	Server    string // Server response header
	PoweredBy string // X-Powered-By response header
}

// rule names a server when its pattern matches.
type rule struct {
	name string
	re   *regexp.Regexp
}

// b is a word boundary for command lines: the start or end of the text, or a
// character that cannot be part of a tool name.
const b = `(?:^|$|[\s/@"'=:(),])`

// r builds a rule with a case-insensitive pattern.
func r(name, pattern string) rule {
	return rule{name, regexp.MustCompile(`(?i)` + pattern)}
}

// frameworks match the command line. Order matters: the first match wins,
// so more specific tools come before the generic runtimes they run on.
var frameworks = []rule{
	r("Claude Code", `^(?:\S*/)?claude(?:\s|$)`),
	r("Next.js", `next-server|next/dist/|`+b+`next(?:\.js)?\s+(?:dev|start)`+b),
	r("Storybook", `storybook`),
	r("Docusaurus", `docusaurus`),
	r("Astro", b+`astro(?:\.js|\.mjs)?\s+(?:dev|preview)|/astro/astro\.js`),
	r("Nuxt", b+`nuxi?(?:\.mjs)?\s+(?:dev|preview|start)|/nuxi?/bin/`),
	r("Remix", `remix\s+(?:dev|vite:dev)|@remix-run/`),
	r("SvelteKit", `svelte-kit`),
	r("Gatsby", b+`gatsby\s+(?:develop|serve)`),
	r("Angular", b+`ng\s+serve|@angular/cli`),
	r("Vite", b+`vite(?:\.js|\.mjs)?(?:\s|$)|/vite/bin/`),
	r("webpack", `webpack-dev-server|`+b+`webpack(?:-cli)?\s+(?:serve|server)`),
	r("Parcel", b+`parcel(?:\s|$)`),
	r("Wrangler", `wrangler`),
	r("Vercel", b+`vercel\s+dev`),
	r("Netlify", b+`netlify\s+dev`),
	r("Expo", b+`expo\s+start|@expo/cli`),
	r("Metro", b+`react-native\s+start|metro/src/`),
	r("Hugo", b+`hugo\s+server`),
	r("Jekyll", b+`jekyll\s+serve`),
	r("MkDocs", b+`mkdocs\s+serve`),
	r("Eleventy", `@11ty/eleventy|`+b+`eleventy\s`),
	r("Rails", b+`rails\s+s(?:erver)?`+b+`|puma`),
	r("Django", `manage\.py\s+runserver`),
	r("Laravel", `artisan\s+serve`),
	r("Uvicorn", `uvicorn`),
	r("Gunicorn", `gunicorn`),
	r("Hypercorn", `hypercorn`),
	r("Flask", b+`flask\s+run`),
	r("FastAPI", b+`fastapi\s+(?:dev|run)`),
	r("Streamlit", `streamlit`),
	r("Jupyter", `jupyter`),
	r("Python http.server", `http\.server|SimpleHTTPServer`),
	r("PHP", b+`php\s+(?:.*\s)?-S\s`),
	r("Caddy", b+`caddy(?:\s|$)`),
	r("nginx", b+`nginx(?:\s|:|$)`),
	r("Apache", b+`(?:httpd|apache2)(?:\s|$)`),
	r("Ollama", `ollama`),
	r("Docker", `com\.docker|docker-proxy|vpnkit|dockerd`),
	r("OrbStack", `orbstack|OrbStack`),
	r("Podman", `gvproxy|podman`),
}

// runtimes name the language runtime when no framework matched.
var runtimes = []rule{
	r("Bun", `^bun$`),
	r("Deno", `^deno$`),
	r("Node.js", `^node(?:js)?$`),
	r("Python", `^python[0-9.]*$`),
	r("Ruby", `^ruby[0-9.]*$`),
	r("PHP", `^php(?:-fpm)?[0-9.]*$`),
	r("Java", `^java$`),
	r(".NET", `^dotnet$`),
	r("Elixir", `^beam\.smp$`),
}

// poweredBy maps known X-Powered-By values to a name.
var poweredBy = []rule{
	r("Next.js", `next\.js`),
	r("Nuxt", `nuxt`),
	r("Express", `express`),
	r("ASP.NET", `asp\.net`),
	r("PHP", `php`),
}

// serverNames maps known Server header products to a friendlier name.
var serverNames = map[string]string{
	"simplehttp": "Python http.server",
	"basehttp":   "Python",
	"werkzeug":   "Flask",
	"wsgiserver": "Django",
	"uvicorn":    "Uvicorn",
	"hypercorn":  "Hypercorn",
	"gunicorn":   "Gunicorn",
	"tornado":    "Tornado",
	"kestrel":    "Kestrel",
	"jetty":      "Jetty",
	"apache":     "Apache",
	"nginx":      "nginx",
	"caddy":      "Caddy",
	"cowboy":     "Cowboy",
	"bandit":     "Phoenix",
	"puma":       "Rails",
	"webrick":    "WEBrick",
	"envoy":      "Envoy",
	"openresty":  "OpenResty",
}

// proxies forward ports for containers or VMs. The server inside is named
// from its Server header when it sends one.
var proxies = map[string]bool{"Docker": true, "OrbStack": true, "Podman": true}

// Framework reports whether the command line names a web framework or web
// server, as opposed to a runtime, a container proxy or nothing known. A
// port whose process is a framework is a web server even when it is too
// busy to answer a probe, such as a dev server building its first page.
func Framework(args string) bool {
	for _, rl := range frameworks {
		if rl.re.MatchString(args) {
			return !proxies[rl.name] && rl.name != "Claude Code" && rl.name != "Ollama"
		}
	}
	return false
}

// Detect names the server, or returns "" when nothing is known about it.
// It tries, in order:
//
//  1. a framework rule on the command line;
//  2. for a container proxy (Docker, OrbStack, Podman), the server inside,
//     as "Docker (nginx)", from the Server or X-Powered-By header;
//  3. the X-Powered-By header, then the Server header;
//  4. the runtime, from the program's file name, then its process name;
//  5. the process name or program file name as they are.
func Detect(in Input) string {
	args := in.Args
	if args == "" {
		args = in.Command
	}
	var fw string
	for _, rl := range frameworks {
		if rl.re.MatchString(args) {
			fw = rl.name
			break
		}
	}
	server := serverName(in.Server)

	if proxies[fw] {
		if server != "" {
			return fw + " (" + server + ")"
		}
		if pb := match(poweredBy, in.PoweredBy); pb != "" {
			return fw + " (" + pb + ")"
		}
		return fw
	}
	if fw != "" {
		return fw
	}
	if pb := match(poweredBy, in.PoweredBy); pb != "" {
		return pb
	}
	if server != "" {
		return server
	}
	exe := strings.ToLower(filepath.Base(firstField(args)))
	if rt := match(runtimes, exe); rt != "" {
		return rt
	}
	if rt := match(runtimes, strings.ToLower(in.Command)); rt != "" {
		return rt
	}
	if in.Command != "" {
		return in.Command
	}
	if f := firstField(args); f != "" {
		return filepath.Base(f)
	}
	return ""
}

// match returns the name of the first rule that matches s, or "".
func match(rules []rule, s string) string {
	if s == "" {
		return ""
	}
	for _, rl := range rules {
		if rl.re.MatchString(s) {
			return rl.name
		}
	}
	return ""
}

// serverName turns a Server header such as "nginx/1.27.0" or
// "SimpleHTTP/0.6 Python/3.12.4" into a short product name.
func serverName(h string) string {
	h = strings.TrimSpace(h)
	if h == "" {
		return ""
	}
	product := firstField(h)
	product, _, _ = strings.Cut(product, "/")
	if name, ok := serverNames[strings.ToLower(product)]; ok {
		return name
	}
	return product
}

// firstField is the first word of s, such as the program of a command
// line. Paths with spaces are rare enough on the command lines of servers
// to ignore.
func firstField(s string) string {
	f := strings.Fields(s)
	if len(f) == 0 {
		return ""
	}
	return f[0]
}
