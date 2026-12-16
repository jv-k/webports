# Changelog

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
