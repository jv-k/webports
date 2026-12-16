package kind

import "testing"

func TestDetect(t *testing.T) {
	cases := []struct {
		name string
		in   Input
		want string
	}{
		{"next-server title", Input{Command: "next-server", Args: "next-server (v15.1.0)"}, "Next.js"},
		{"next dev", Input{Command: "node", Args: "node /app/node_modules/.bin/next dev -p 3620"}, "Next.js"},
		{"vite", Input{Command: "node", Args: "node /Users/me/game/node_modules/.bin/vite"}, "Vite"},
		{"vite in a path is not vite", Input{Command: "node", Args: "node /Users/me/invite/server.js"}, "Node.js"},
		{"astro", Input{Command: "node", Args: "node /site/node_modules/.bin/astro dev"}, "Astro"},
		{"storybook", Input{Command: "node", Args: "node node_modules/.bin/storybook dev -p 6006"}, "Storybook"},
		{"django", Input{Command: "Python", Args: "/usr/bin/python3 manage.py runserver"}, "Django"},
		{"http.server", Input{Command: "python3", Args: "python3 -m http.server 8000"}, "Python http.server"},
		{"uvicorn", Input{Command: "python3", Args: "python3 -m uvicorn app:app --reload"}, "Uvicorn"},
		{"rails", Input{Command: "ruby", Args: "puma 6.4.2 (tcp://localhost:3000) [app]"}, "Rails"},
		{"php", Input{Command: "php", Args: "php -S localhost:8000"}, "PHP"},
		{"hugo", Input{Command: "hugo", Args: "hugo server -D"}, "Hugo"},
		{"claude code", Input{Command: "2.1.346", Args: "claude --resume abc"}, "Claude Code"},
		{"docker with nginx inside", Input{Command: "com.docke", Args: "/Applications/Docker.app/Contents/MacOS/com.docker.backend", Server: "nginx/1.27.0"}, "Docker (nginx)"},
		{"docker alone", Input{Command: "com.docke", Args: "/Applications/Docker.app/Contents/MacOS/com.docker.backend"}, "Docker"},
		{"express from header", Input{Command: "node", Args: "node server.js", PoweredBy: "Express"}, "Express"},
		{"server header", Input{Command: "myapp", Args: "./myapp", Server: "Werkzeug/3.0.1 Python/3.12.1"}, "Flask"},
		{"unknown server header", Input{Command: "myapp", Args: "./myapp", Server: "Acme/2"}, "Acme"},
		{"bun runtime", Input{Command: "bun", Args: "bun run index.ts"}, "Bun"},
		{"plain binary", Input{Command: "myapp", Args: "/usr/local/bin/myapp --port 9000"}, "myapp"},
		{"nothing known", Input{}, ""},
		// Windows command lines: backslashes, quoted paths and ".exe".
		{"windows node", Input{Command: "node", Args: `"C:\Program Files\nodejs\node.exe" server.js`}, "Node.js"},
		{"windows vite", Input{Command: "node", Args: `"C:\Program Files\nodejs\node.exe" C:\code\shop\node_modules\vite\bin\vite.js`}, "Vite"},
		{"windows php", Input{Command: "php", Args: `C:\php\php.exe -S localhost:8000`}, "PHP"},
		{"windows python", Input{Command: "python", Args: `C:\Python313\python.exe -m http.server 8000`}, "Python http.server"},
		{"windows plain binary", Input{Command: "myapp", Args: `"C:\Tools\My App\myapp.EXE" --port 9000`}, "myapp"},
		{"wsl with nginx inside", Input{Command: "wslrelay", Args: `C:\Program Files\WSL\wslrelay.exe --mode 2`, Server: "nginx/1.27.0"}, "WSL (nginx)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Detect(c.in); got != c.want {
				t.Errorf("Detect(%+v) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

func TestFramework(t *testing.T) {
	for args, want := range map[string]bool{
		"next-server (v15.1.0)":       true,
		"node node_modules/.bin/vite": true,
		"node server.js":              false,
		"/Applications/Docker.app/Contents/MacOS/com.docker.backend": false,
		"claude --resume x": false,
		`"C:\Program Files\nodejs\node.exe" node_modules\next\dist\bin\next dev`: true,
	} {
		if got := Framework(args); got != want {
			t.Errorf("Framework(%q) = %v, want %v", args, got, want)
		}
	}
}

func TestForwarder(t *testing.T) {
	for args, want := range map[string]bool{
		`C:\Program Files\WSL\wslrelay.exe --mode 2`:                 true,
		"/Applications/Docker.app/Contents/MacOS/com.docker.backend": true,
		"node server.js": false,
		"":               false,
	} {
		if got := Forwarder(args); got != want {
			t.Errorf("Forwarder(%q) = %v, want %v", args, got, want)
		}
	}
}
