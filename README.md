<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/jv-k/webports/main/img/wordmark-dark.png">
    <img src="https://raw.githubusercontent.com/jv-k/webports/main/img/wordmark-light.png" alt="webports" width="300">
  </picture>
</h1>

<div align="center">
  <p>
    <a href="https://github.com/jv-k/webports/actions/workflows/ci.yml"><img src="https://github.com/jv-k/webports/actions/workflows/ci.yml/badge.svg" alt="CI status"></a>
    <a href="https://github.com/jv-k/webports/releases/latest"><img src="https://img.shields.io/github/v/release/jv-k/webports" alt="Latest release"></a>
    <a href="https://pkg.go.dev/github.com/jv-k/webports"><img src="https://pkg.go.dev/badge/github.com/jv-k/webports.svg" alt="Go reference"></a>
    <a href="LICENSE"><img src="https://img.shields.io/badge/licence-MIT-blue.svg" alt="MIT licence"></a>
  </p>
  <p><strong>Lists the web servers running on your machine, in a table that fits the terminal.</strong></p>
  <img src="https://raw.githubusercontent.com/jv-k/webports/main/img/table.png" alt="webports lists four servers in a table with rounded borders: Node on port 3000, Vite on 5173, Python's http.server on 8000 and PHP on 8080, each with its PID, URL, page title and project folder.">
</div>

`webports` finds every listening TCP port, asks each one for its home page,
and lists the ports that answer with one. It does not guess from process
names or a list of known ports, so it finds any web server: Next.js, Vite,
Rails, Django, `python -m http.server`, PHP, a Docker container, nginx or a Go
binary.

A port that answers only with an error and no page, such as a tool's internal
API, is not a web server you would open, so it is hidden. `--all` shows it.

## The table fits the terminal

`webports` reads the terminal width and picks the layout that fits:

1. A wide terminal gets every column.
2. As the terminal narrows, TITLE, DIR and KIND get shorter, with an
   ellipsis. A path loses its start, so the project name at the end stays
   visible.
3. Next, columns drop out in this order: TITLE, NETWORK, STATUS, PORT (the
   URL already shows the port), then KIND.
4. When even the smallest table does not fit, each server prints as a short
   card with a bar in the colour of its kind:

<p align="center">
  <img src="https://raw.githubusercontent.com/jv-k/webports/main/img/narrow.png" alt="The same four servers at 44 columns, each as a card: the port, kind and PID on the first line, then the URL, the page title and the folder beside a coloured bar." width="420">
</p>

When the output goes to a pipe or a file, it is plain text with no width
limit, and nothing is cut. Use `--width N` to lay out for a given width.

## Install

With Homebrew (macOS and Linux):

```sh
brew install jv-k/tap/webports
```

With Go 1.26 or later:

```sh
go install github.com/jv-k/webports@latest
```

Or download a binary for macOS, Linux or Windows from the
[releases page](https://github.com/jv-k/webports/releases). On Windows, unzip
`webports.exe` into a folder on your `PATH`.

## Use

<p align="center">
  <img src="https://raw.githubusercontent.com/jv-k/webports/main/img/screenshot.png" alt="webports --help: the gradient wordmark, the version, and the usage, commands, flags, environment and examples." width="700">
</p>

```
webports              list the web servers
webports --all        also list ports that answer only with an error, ports
                      that do not speak HTTP, and the system's own servers
webports --json       print JSON, for scripts
webports -w 80        lay out for 80 columns
webports -t 2s        wait up to 2 seconds for each port (default 800ms)
webports update       update to the latest release
```

Each row shows:

| Column  | What it shows                                                        |
| ------- | -------------------------------------------------------------------- |
| PORT    | The TCP port.                                                        |
| PID     | The process ID. Stop the server with `kill <PID>`.                   |
| KIND    | The kind of server, from its command line and its response headers. |
| STATUS  | The HTTP status, with `--all`, for a port that answers with an error. |
| URL     | The local address to open. Terminals that support links make it clickable. |
| NETWORK | The address for other devices on your network, if the server listens on every interface. |
| TITLE   | The `<title>` of the page at `/`.                                    |
| DIR     | The folder the server runs from, with the project in bold.           |

Colour is on when the output is a terminal, and it follows a light or a dark
background. `--no-color` or `NO_COLOR` turns colour off, and
`WEBPORTS_THEME=light` or `dark` skips the question to the terminal.

## Update

```sh
webports update            # install the latest release
webports update --dry-run  # show what it would do
```

`webports update` uses the tool that installed it: `brew upgrade` for
Homebrew, `go install` for a Go install. A binary from the releases page
downloads the new archive, checks it against the release's `checksums.txt`,
and replaces itself. A failed check leaves the old binary as it was.

## How it works

1. **Find listeners.** On macOS and BSD, `webports` runs `lsof` to list the
   listening TCP sockets, then `ps` and `lsof` once each for the command
   lines and working folders. On Linux, it reads `/proc/net/tcp`,
   `/proc/net/tcp6` and `/proc/<pid>`. On Windows, it asks the IP Helper
   API for the listening sockets and their owners, as `netstat -ano` does,
   and reads each process's command line and working folder from its
   memory, as Task Manager does.
2. **Probe.** It sends one `GET /` to each port, all in parallel, first over
   HTTP and then over HTTPS if the port did not answer in HTTP. It accepts
   self-signed certificates, does not follow redirects, and never uses a
   proxy.
3. **Name the server.** It matches the command line against known tools,
   then reads the `X-Powered-By` and `Server` headers.
4. **Keep the web servers.** A port is listed when it answers with a status
   below 400 or with an HTML page. A known dev server that is too busy to
   answer, for example while it builds its first page, is listed too. Ports
   that answer only with an error, ports that do not speak HTTP (such as
   databases), and the operating system's own servers (such as AirPlay on
   macOS and CUPS on Linux) are hidden unless you pass `--all`.

### Things to know

- **The probe is a real request.** Each port gets one `GET /`. On a dev
  server, this can start a page build, as opening the page in a browser
  would.
- **Without root, you see your own processes only.** Run `sudo webports` to
  see servers that other users run. On Windows, other users' servers are
  listed, but their command and folder need an Administrator terminal.
- **On Windows, servers in WSL 2 show as `WSL`.** WSL forwards their ports
  to Windows through `wslrelay`, so `webports` sees that program, not the
  server inside. The `Server` header names it when the server sends one, as
  in `WSL (nginx)`.

## Develop

```sh
go test -race ./...
go run .
pnpm screenshots   # render the README pictures (CI does this on main)
```

To cut a release, see [RELEASING.md](RELEASING.md).

## Licence

[MIT](LICENSE)
