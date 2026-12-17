# Changelog

## Unreleased

- **Help screen.** Section headings are rounded pills, drawn with Nerd Font
  round caps; `WEBPORTS_NERD_FONT=0` draws square ones. The EXAMPLES heading
  and its rows are gray. The closing note starts with "Tip:", and the
  description no longer mentions the table layout.

## 0.3.0

- **Windows support.** `webports` lists the web servers on Windows 10 and
  later, with each server's kind, command line and project folder. Releases
  include `.zip` archives for Windows on amd64 and arm64, and
  `webports update` replaces a running `webports.exe`.
- **WSL 2 and Windows paths.** Servers in WSL 2 show as `WSL`, with the
  server inside when its `Server` header names it. Windows command lines,
  quoted paths and `.exe` names are recognised, and programs in the Windows
  folder count as system servers.

## 0.2.0

- **Only real web servers by default.** A port that answers only with an
  error and no page, such as a tool's internal API that returns 404, is
  hidden. `--all` shows it, with a STATUS column.
- **Styled with Lip Gloss.** Rounded borders, a colour for each kind of
  server, clickable URLs in terminals that support links, and the project
  folder in bold. Colours follow a light or a dark terminal.
- **Cards for narrow terminals.** Below the narrowest table, each server is a
  short card with a coloured bar.
- **`webports update`.** Updates webports with the tool that installed it:
  Homebrew, `go install`, or a checked download for a release binary.
  `--dry-run` shows the plan.
- **A help screen** with the webports wordmark.

## 0.1.0

- First release: lists the listening TCP ports that answer HTTP or HTTPS,
  with PID, kind, URLs, page title and folder, in a table that fits the
  terminal.
