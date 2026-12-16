# webports

[![CI](https://github.com/jv-k/webports/actions/workflows/ci.yml/badge.svg)](https://github.com/jv-k/webports/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/jv-k/webports)](https://github.com/jv-k/webports/releases)
[![Go Reference](https://pkg.go.dev/badge/github.com/jv-k/webports.svg)](https://pkg.go.dev/github.com/jv-k/webports)

`webports` lists the web servers that run on your machine. It finds every
listening TCP port, sends each port one `GET /` request, and keeps the ports
that answer in HTTP or HTTPS. It does not guess from process names or from a
list of known ports, so it finds any web server: Next.js, Vite, Rails, Django,
`python -m http.server`, a Docker container, nginx or a Go binary.

```
┌──────┬──────┬────────────────┬───────────────────────┬──────────────────────────┬─────────────────────┬──────────────────────┐
│ PORT │ PID  │ KIND           │ URL                   │ NETWORK                  │ TITLE               │ DIR                  │
├──────┼──────┼────────────────┼───────────────────────┼──────────────────────────┼─────────────────────┼──────────────────────┤
│ 3000 │ 4242 │ Next.js        │ http://localhost:3000 │ http://192.168.1.20:3000 │ Acme Dashboard      │ ~/Dev/acme/dashboard │
│ 5173 │ 818  │ Vite           │ http://localhost:5173 │                          │ Ice Climber         │ ~/Dev/game           │
│ 8000 │ 9120 │ Django         │ http://localhost:8000 │                          │ Site administration │ ~/Dev/shop           │
│ 8080 │ 1337 │ Docker (nginx) │ http://localhost:8080 │ http://192.168.1.20:8080 │ Welcome to nginx!   │ /                    │
└──────┴──────┴────────────────┴───────────────────────┴──────────────────────────┴─────────────────────┴──────────────────────┘
4 web servers. 6 more listening ports not shown; --all lists them.
Stop one with: kill <PID>
```

## The table fits the terminal

`webports` reads the terminal width and picks the layout that fits:

1. A wide terminal gets every column.
2. As the terminal narrows, TITLE, DIR and KIND get shorter, with an
   ellipsis. A path loses its start, so the project name at the end stays
   visible.
3. Next, columns drop out in this order: TITLE, NETWORK, PORT (the URL
   already shows the port), then KIND.
4. When even the smallest table does not fit, each server prints as a short
   block of lines:

```
:3000  Next.js  pid 4242
  http://localhost:3000
  http://192.168.1.20:3000
  Acme Dashboard
  ~/Dev/acme/dashboard
```

When the output goes to a pipe or a file, there is no width limit and
nothing is cut. Use `--width N` to lay out for a given width.

## Install

With Homebrew (macOS and Linux):

```sh
brew install jv-k/tap/webports
```

With Go 1.26 or later:

```sh
go install github.com/jv-k/webports@latest
```

Or download a binary for macOS or Linux from the
[releases page](https://github.com/jv-k/webports/releases).

## Use

```
webports            list the web servers
webports --all      also list ports that do not answer HTTP, and the web
                    servers that are part of the operating system
webports --json     print JSON, for scripts
webports -w 80      lay out for 80 columns
webports -t 2s      wait up to 2 seconds for each port (default 800ms)
```

Each row shows:

| Column  | What it shows                                                        |
| ------- | -------------------------------------------------------------------- |
| PORT    | The TCP port.                                                        |
| PID     | The process ID. Stop the server with `kill <PID>`.                   |
| KIND    | The kind of server, from its command line and its response headers. |
| URL     | The local address to open.                                           |
| NETWORK | The address for other devices on your network, if the server listens on every interface. |
| TITLE   | The `<title>` of the page at `/`.                                    |
| DIR     | The folder the server runs from.                                     |

Colour is on when the output is a terminal. `--no-color` or the `NO_COLOR`
environment variable turns it off.

## How it works

1. **Find listeners.** On macOS and BSD, `webports` runs `lsof` to list the
   listening TCP sockets, then `ps` and `lsof` once each for the command
   lines and working folders. On Linux, it reads `/proc/net/tcp`,
   `/proc/net/tcp6` and `/proc/<pid>`.
2. **Probe.** It sends one `GET /` to each port, all in parallel, first over
   HTTP and then over HTTPS if the port did not answer in HTTP. It accepts
   self-signed certificates, does not follow redirects, and never uses a
   proxy.
3. **Name the server.** It matches the command line against known tools,
   then reads the `X-Powered-By` and `Server` headers.
4. **Hide noise.** By default it hides ports that do not answer HTTP (such as
   databases) and the web servers of the operating system (such as AirPlay
   on macOS and CUPS on Linux). `--all` shows them.

### Things to know

- **The probe is a real request.** Each port gets one `GET /`. On a dev
  server, this can start a page build, as opening the page in a browser
  would.
- **Without root, you see your own processes only.** Run `sudo webports` to
  see servers that other users run.
- **Windows is not supported yet.**

## Develop

```sh
go test -race ./...
go run .
```

Releases are built by [GoReleaser](https://goreleaser.com) when a `vX.Y.Z`
tag is pushed.

## Licence

[MIT](LICENSE)
