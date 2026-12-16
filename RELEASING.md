# Releasing webports

A release tags a version and lets CI publish it.
[VerBump](https://github.com/jv-k/VerBump) cuts it, the same way as jv-k's
other tools.

`package.json` holds the version. VerBump reads and bumps it, then tags
`vX.Y.Z`. The Go binary takes its version from that tag at build time, so no
Go file holds a version.

## Cut a release

1. Write the `CHANGELOG.md` section for the new version, headed `## X.Y.Z`.
   VerBump runs with `-c` and leaves the changelog alone.
2. On `main`, with `pnpm install` done (it provides the `verbump` command),
   run:

       pnpm bump-release

The task runs in four steps, and nothing leaves the machine until the third
one passes. Steps 1 and 3 are VerBump's own hooks, `PRE_BUMP_CMD` and
`POST_TAG_CMD` in `.verbumprc`:

1. `scripts/preflight.sh` checks for a clean tree on `main`, then runs gofmt,
   `go vet`, the tests and `scripts/smoke.sh`, a real run against a live web
   server.
2. VerBump asks for the version, bumps `package.json`, commits and tags
   `vX.Y.Z`. To skip the question, run `pnpm bump-release -v X.Y.Z`.
3. `scripts/postflight.sh` checks a clean tree, a `HEAD` tagged to match
   `package.json`, a changelog section for the version, and a binary that
   reports the version.
4. VerBump pushes the commit and tag to `origin` and publishes the GitHub
   release with generated notes. The tag starts `release.yml`, where
   GoReleaser builds the binaries and the source archive and adds them to
   that release.

If step 3 fails, nothing is public. Undo the tag with `verbump --undo X.Y.Z`,
fix the cause and start again.

## After the release

- **Homebrew.** The tap's bump workflow checks for a new tag every 6 hours
  and points `Formula/webports.rb` at the new source archive. To update it at
  once, after `release.yml` has finished, run:

      gh workflow run bump-formula.yml -R jv-k/homebrew-tap

- **Screenshots.** `screenshots.yml` renders the README pictures again for
  each published release and commits them to `main`.
- **Self-update.** `webports update` finds the new release on its own: it
  reads where `/releases/latest` redirects.
