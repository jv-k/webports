# Changelog

## 0.3.1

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

- **Error-only ports hidden by default.** A port whose response has an error
  status (400 or higher) and no HTML body, such as an internal API endpoint
  that returns 404, is hidden. `--all` lists it, with a STATUS column.
- **Styled with Lip Gloss.** Rounded borders, a colour for each kind of
  server, clickable URLs in terminals that support links, and the project
  folder in bold. Separate palettes for light and dark backgrounds.
- **Card layout for narrow widths.** If no table layout fits, each server is
  printed as a card with a coloured bar.
- **`webports update`.** Updates webports with the tool that installed it:
  Homebrew, `go install`, or a checked download for a release binary.
  `--dry-run` prints the planned action.
- **A help screen** with the webports wordmark.

## 0.1.0

- First release: lists the listening TCP ports that respond to HTTP or
  HTTPS, with PID, kind, URLs, page title and folder.
