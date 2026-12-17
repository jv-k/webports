# Releasing webports

A release tags a version and lets CI publish it.
[VerBump](https://github.com/jv-k/VerBump) cuts it, the same way as jv-k's
other tools.

`package.json` holds the version. VerBump reads and bumps it, then tags
`vX.Y.Z`. The Go binary takes its version from that tag at build time, so no
Go file holds a version.

## Cut a release

1. In `CHANGELOG.md`, rename the `## Unreleased` section, where changes
   collect between releases, to `## X.Y.Z`, and commit it. VerBump runs
   with `-c` and leaves the changelog alone, and step 3 below fails without
   that heading.
2. On `main`, with `pnpm install` done (it provides the `verbump` command),
   run:

       pnpm bump-release

The task runs in four steps, and nothing leaves the machine until the third
one passes. Steps 1 and 3 are VerBump's own hooks, `PRE_BUMP_CMD` and
`POST_TAG_CMD` in `.verbumprc`:

1. `scripts/preflight.sh` checks for a clean tree on `main`, then runs gofmt,
   `go vet`, the tests and `scripts/smoke.sh`, a real run against a live web
   server.
2. VerBump prompts for the version, bumps `package.json`, commits and tags
   `vX.Y.Z`. To skip the question, run `pnpm bump-release -v X.Y.Z`.
3. `scripts/postflight.sh` checks a clean tree, a `HEAD` tagged to match
   `package.json`, a changelog section for the version, and a binary that
   reports the version.
4. VerBump pushes the commit and tag to `origin` and publishes the GitHub
   release. The tag starts `release.yml`: GoReleaser builds the archives
   for macOS and Linux (`.tar.gz`) and Windows (`.zip`), the source archive
   and `checksums.txt`, and adds them to the release. The workflow then
   replaces VerBump's generated notes with the version's `CHANGELOG.md`
   section and a compare link.

If step 3 fails, nothing is public. Undo the bump commit and tag with
`verbump --undo X.Y.Z`, fix the cause and start again. If the bump commit is
already on `main`, as when a later commit was pushed on top of it, do not
bump again: move the tag with `git tag -f -a vX.Y.Z -m "Tag version X.Y.Z."`,
run `bash scripts/postflight.sh`, push the tag, and publish the release with
`gh release create vX.Y.Z --verify-tag`.

## After the release

- **Homebrew.** The tap's bump workflow checks for a new tag every 6 hours
  and points `Formula/webports.rb` at the new source archive. To update it at
  once, after `release.yml` has finished, run:

      gh workflow run bump-formula.yml -R jv-k/homebrew-tap

- **Screenshots.** `screenshots.yml` renders the README pictures again for
  each published release and commits them to `main`.
- **Self-update.** `webports update` finds the new release on its own: it
  reads where `/releases/latest` redirects.
