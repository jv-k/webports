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
  <p><strong>Lists the HTTP and HTTPS servers listening on your machine.</strong></p>
  <img src="https://raw.githubusercontent.com/jv-k/webports/main/img/table.png" alt="webports lists four servers in a table with rounded borders: Node on port 3000, Vite on 5173, Python's http.server on 8000 and PHP on 8080, each with its PID, URL, page title and project folder.">
</div>

`webports` enumerates the listening TCP sockets, sends `GET /` to each port
over HTTP, then over HTTPS if HTTP fails, and lists each port that returns a
status below 400 or an HTML document. Detection uses the HTTP response, not
process names or a list of well-known ports, so it finds any web server:
Next.js, Vite, Rails, Django, `python -m http.server`, PHP, a Docker
container, nginx or a Go binary.

Ports that return an error status (400 or higher) with no HTML body, such as
internal API endpoints, are hidden. `--all` lists them.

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

Each table row shows:

| Column  | What it shows                                                        |
| ------- | -------------------------------------------------------------------- |
| PORT    | The TCP port.                                                        |
| PID     | The process ID. Stop the server with `kill <PID>`.                   |
| KIND    | The kind of server, from its command line and its response headers. |
| STATUS  | The HTTP status code, with `--all`, for a port that returns an error status. |
| URL     | The local address, as an OSC 8 hyperlink in terminals that support it. |
| NETWORK | The address for other devices on your network, if the server listens on every interface. |
| TITLE   | The `<title>` of the page at `/`.                                    |
| DIR     | The folder the server runs from, with the project in bold.           |

Colour is on when stdout is a terminal, with separate palettes for light and
dark backgrounds. The rounded help headings use the Powerline round caps
U+E0B6 and U+E0B4, which only Nerd Fonts include.

## Update

`webports update` uses the installation method: `brew upgrade` for
Homebrew, `go install` for a Go install. For a binary from the releases
page, it downloads the new archive, verifies it against the release's
`checksums.txt`, and replaces the binary. If verification fails, the
installed binary is not changed.

## Notes

- **The probe is a real request.** Each port receives one `GET /`. On a dev
  server, this can trigger a page build.
- **On Windows, servers in WSL 2 show as `WSL`.** WSL forwards their ports
  to Windows through `wslrelay`, so `webports` reports that program, not the
  server inside. If the server sets a `Server` header, its product name is
  appended, as in `WSL (nginx)`.

## Develop

```sh
go test -race ./...
go run .
pnpm screenshots   # render the README pictures (CI does this on main)
```

To cut a release, see [RELEASING.md](RELEASING.md).

## Licence

[MIT](LICENSE)
