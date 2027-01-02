# Contributing to githints

Thank you for helping improve githints. This guide covers building, testing,
conventions and releases. The design is described in
[docs/architecture.md](docs/architecture.md).

## Requirements

- The Go version in `go.mod` (currently 1.26.12) or later. The floor tracks
  standard-library CVEs rather than language features, and `govulncheck` in CI
  enforces it; `os.Root.MkdirAll`, which the file-confinement code depends on,
  arrived in 1.25. CI reads the version from `go.mod`, so bumping it there is the
  only change needed.
- `git` on `PATH`: tests create temporary repositories and run the real binary.
- Linux, macOS or Windows (Windows needs
  [Git for Windows](https://gitforwindows.org/), which provides the POSIX sh the
  hooks run in).
- A C toolchain for `go test -race`, which needs cgo. On Windows,
  `winget install BrechtSanders.WinLibs.POSIX.UCRT` provides a self-contained
  mingw-w64; the Go distribution alone is not enough.
- [golangci-lint](https://golangci-lint.run/) and
  `go install golang.org/x/vuln/cmd/govulncheck@latest`, at the versions pinned in
  `.github/workflows/ci.yml`.

## Build

```sh
go build -o githints .
```

The binary at the repository root is gitignored. `go mod tidy -diff` must print
nothing: CI checks that the committed module graph is tidy, and releases build
exactly what is committed.

## Test

Run the whole gate before claiming a change works:

```sh
gofmt -l .            # must print nothing
go vet ./...
go test -race ./...
golangci-lint run ./...
govulncheck ./...
```

CI runs it on Linux, macOS and Windows. Tests that need a file symlink skip on
Windows without Developer Mode; directory links fall back to a junction.

Fuzz targets (`FuzzBlankerLineCount`, `FuzzExportersEscape`, `FuzzParse` for note
files, `FuzzNeutralize` for CSV cells) run as ordinary tests over their seed
corpus; to fuzz for real:

```sh
go test -run=^$ -fuzz=FuzzExportersEscape -fuzztime=60s ./internal/index/graphexport/
go test -run=^$ -fuzz=FuzzParse -fuzztime=60s ./internal/notes/
```

Anything that guards by *location* (a destination, a link, a junction) needs a
Windows run, not just a Linux one: since Go 1.23 `filepath.EvalSymlinks` does not
resolve a Windows junction, which a Linux test cannot show. Windows Application
Control can refuse to launch freshly built test binaries on some machines; CI's
Windows job is the reference.

## Project layout

The package map, with what each package owns, is in
[docs/architecture.md](docs/architecture.md#package-layout). In short:
`main.go` is a thin entry point; the CLI lives under `internal/cli/` with one
subpackage per command area (`initialize`, `hooks`, `record`, `verify`, `read`,
`graph`, `indexcmd`, `salt`, `doctor`, `mcpcfg`, `setup`, `teardown`, `serve`)
plus shared helpers in `internal/cli/core` and managed-artifact primitives in
`internal/managed`. `internal/` holds the store, recorder, renderers, integrity,
git access, file and text safety, the structural index and the MCP server, and
the newer `internal/brief` (session digest), `internal/notes` (markdown notes) and
`internal/export` (export pack). `githints note` and `githints export` are the
`notecmd` and `exportcmd` subpackages.

## Conventions

- Tests use the standard library `testing` package only: no testify, no external
  fixtures. A regression test should fail on the code before the fix; check that
  it does.
- Return errors; do not panic. Code that runs inside a git hook must never crash
  a commit.
- Wrap errors with `fmt.Errorf("...: %w", err)`. A deliberately ignored error is
  written `_ =` (or `x, _ :=`) with a comment saying why.
- Keep comments that explain non-obvious behaviour or security rationale; do not
  restate the next line.
- Every cap is enforced in Go, not only declared in a tool schema.
- githints-managed files are read and written through `internal/safefs`; text
  from recorded data, file names or symbols is displayed through
  `internal/textsafe`. Do not add a second escaper or credential list.
- Nothing but JSON-RPC may reach stdout in `serve` mode; diagnostics go to
  stderr.

[CLAUDE.md](CLAUDE.md) lists the invariants that must not regress, each with the
test that guards it.

## Commit messages

[Conventional Commits](https://www.conventionalcommits.org/): the release
changelog is grouped by type.

```
feat(index): resolve imports per package in monorepos
fix(security): confine githints file I/O so links cannot escape the repo
docs: reorganize the usage guide
```

## Sign-off

Every commit in a pull request carries a `Signed-off-by` trailer with the
author's name and email, certifying the
[Developer Certificate of Origin](https://developercertificate.org/): that you
wrote the change, or otherwise have the right to submit it under the project's
license.

```sh
git commit -s -m "fix(index): ..."      # adds: Signed-off-by: Your Name <you@example.com>
git rebase --signoff origin/dev         # signs off commits you already made
```

The trailer must match the commit's author exactly. The `DCO` workflow checks
every non-merge commit a pull request adds; Dependabot and other GitHub bots are
exempt. `.github/scripts/check-dco.sh BASE HEAD` runs the same check locally.

## Common changes

### Schema changes

Use additive migrations in `internal/store/store.go` rather than rewriting the
base schema; existing stores upgrade when they open. Migrations run on every
open, concurrently from the hook and the MCP server, so one must never take
something away from other connections even briefly, and a destructive step has
to be guarded (see `migrateLegacySource`).

The signed payload (`hmacPayload` in `internal/integrity`) is an on-disk format:
adding a field without `omitempty` changes the bytes of every existing row and
breaks every stored HMAC and anchored root at once. New fields must be
`omitempty`, and `TestHMACPayloadBytesAreFrozen`, `TestComputeHMACChainIsFrozen`
and `TestAnchorRootsAreFrozen` fail if old rows would stop verifying. A change
that old binaries cannot read also needs a line in the changelog's upgrade notes. The index database is a
cache and can change freely (it is rebuilt), but bump
`index.ResolverVersion` when a change makes stored import keys disagree with
newly computed ones.

### Adding an MCP tool

1. Register it in `internal/mcpserver/server.go` with a description that is
   accurate: for some clients it is the only guidance they show.
2. Read arguments through the mcp-go helpers (`RequireString`, `GetString`,
   `GetInt`, `GetBool`), never by indexing `Params.Arguments`; the helpers accept
   the string-encoded numbers some clients send.
3. Clamp limits with `clampLimit` and cap sizes in Go.
4. Reuse `recorder.Record` / `BatchRecord` for writes.
5. Add a CLI twin if it is a read tool, and a test.
6. Mention it in the server `instructions` string, in `docs/usage.md`, in the
   tool table of `AGENTS.md` and in the managed block (`internal/managed/markers.go`).
7. Every tool schema is paid for in every session's `tools/list`. Fold a new
   behavior into an existing tool where it fits (the brief rides on
   `get_session_context`; `search_notes` also reads one note) before adding one.

### Adding a language or framework

See [docs/extensibility.md](docs/extensibility.md). Usually a JSON file, a
fixture and a test.

### Adding an MCP client to `setup`

Add an entry to `mcpClientList` in `internal/cli/mcpcfg/mcpcfg.go`, working from the client's own
documentation (and source, where the docs are silent): the file, the top-level
key, the exact entry shape, whether the server starts in the project directory
(if not documented, pin the root), and how to detect the client. Add its shape to
`TestClientEntryShapes` and a row to the client table in `docs/usage.md`.

## Self-tracking

This repository tracks its own development with githints, in CLI mode: the
binary is built at the repository root and run as `./githints`. Record each
change with `./githints record` as [AGENTS.md](AGENTS.md) describes.

`AGENTS.md` here is hand-written and more detailed than the generic block
`githints init` installs, so running `init` in this repository appends a
redundant managed block to it; delete that block afterwards (everything between
the `<!-- >>> githints (managed) -->` markers). `githints upgrade` leaves a file
without a block alone, so after building, `./githints upgrade` is the safe way
to point the hooks at the new binary. `CLAUDE.md` is the normal case:
its managed block is the `@AGENTS.md` import, and the development guidance lives
below it.

Do not commit `.githints/`, the binary, or the MCP client configs `setup` writes
for this repository (they name this machine's paths); `.gitignore` covers them.

## Cutting a release

Work lands on `dev`, then `dev` merges to `main`. Before tagging, move the
`Unreleased` section of [CHANGELOG.md](CHANGELOG.md) under the new version with its
date. A release is an annotated tag on `main`:

```sh
git checkout main && git pull
# The message becomes the top of the release notes. Its first paragraph is
# the tag's subject and is NOT in the notes: make it one line, such as
# "githints v0.2.5". --cleanup=verbatim keeps the changelog's "###" headings,
# which git would otherwise strip as comments.
git tag -a --cleanup=verbatim v0.2.5 -F notes.md
git push origin v0.2.5
```

- **The tag body becomes the release notes.** `.goreleaser.yml` puts
  `{{ .TagBody }}` at the top: everything after the message's first paragraph,
  which git keeps as the subject. A summary written as the first paragraph is
  dropped from the notes: v0.7.0 and v0.7.1 lost theirs, and v0.7.1 its
  headings too, tagged without `--cleanup=verbatim` (its draft's notes were
  fixed by hand). So `notes.md` starts with a one-line subject and a blank
  line. Then comes the body: a summary, upgrade notes (for example, "run
  `githints index` once"), and the new version's section of `CHANGELOG.md`, so
  there is one source of truth. Before running `sign-release.sh`, read the
  draft's notes with `gh release view vX.Y.Z` and fix them there if they are
  wrong. Below the body, GoReleaser adds a changelog grouped by commit type,
  which lists commit subjects only: a large change committed as one `feat:` is
  one line there, so the tag body is where the story belongs.
- **The release cannot publish unless CI passes on that commit.** `release.yml`
  runs `ci.yml` as a reusable workflow and the publish job needs it.
- **The release is a draft until you sign it.** GoReleaser creates it as a
  draft (`draft: true`), which `githints update` and the install scripts never
  see. Then, on your machine, with the offline key:

  ```sh
  scripts/sign-release.sh v0.2.5
  ```

  It downloads the draft, checks every asset against `checksums.txt` and the
  provenance attestation, rebuilds the binaries at the tag and compares them
  with the ones in the archives, signs `checksums.txt` with minisign, uploads
  `checksums.txt.minisig` and publishes. See [Signing releases](#signing-releases).
- **Do not create the GitHub release by hand.** Pushing the tag is the whole
  release: GoReleaser creates the release and uploads the binaries. A release
  made first in the web UI has no binaries but becomes "latest", so `install.sh`
  and `install.ps1` fail for everyone, CI's install step with them, and the
  release workflow, which runs that CI, can then never publish. v0.2.4 hit
  this; the fix was to delete the empty release (keeping the tag) and re-run
  the release workflow.
- Releases build exactly the committed module graph (no `go mod tidy` at release
  time), with pinned tool versions, without a restored build cache, and with
  build-provenance attestations for the archives, the native packages and
  `checksums.txt`.
- **The binaries are reproducible.** `-trimpath`, the commit's timestamp for file
  times and for the stamped date: `goreleaser build --snapshot --clean` twice on
  the same commit gives identical binaries. (Archives and packages also hold
  LICENSE and the docs, whose file times come from the checkout.)
- **A tag with a pre-release part (`v0.6.0-rc.1`) publishes as a pre-release**
  (`prerelease: auto`), so it never becomes "Latest", which the install scripts
  and `githints update` follow. `githints update -version v0.6.0-rc.1` installs
  one on purpose.

To check what a release would produce without publishing:

```sh
goreleaser check
goreleaser release --clean --skip=publish,announce,validate
cat dist/CHANGELOG.md
```

There are deliberately no SBOMs: a static Go binary carries its dependency graph
(`go version -m githints`), and `govulncheck -mode=binary` scans a shipped
artifact directly. The provenance attestation is kept because build origin is
the one thing the binary cannot report about itself:

```sh
gh attestation verify <file> --repo cjrdz/githints
```

## Signing releases

`githints update` installs a release only if its `checksums.txt` carries a
minisign signature by a key built into githints (`releaseKeys` in
`internal/update/signature.go`, and `RELEASE_KEY` in `install.sh` and
`install.ps1`, which a test keeps equal). The private key never goes to CI or
GitHub: a key the release workflow could read would sign whatever a compromised
workflow built.

Setting up a key, once:

```sh
minisign -G -p githints-release.pub -s ~/.minisign/githints-release.key
```

Use a strong password and keep a backup of the `.key` file offline. The second
line of the `.pub` file goes into `releaseKeys` and both install scripts.

Signatures are made in minisign's legacy Ed25519 mode (`-S -l`), which the
updater checks with Go's standard library; the default prehashed mode needs
BLAKE2b and is refused. `scripts/sign-release.sh` does this for you.

What `scripts/sign-release.sh` needs on the signing machine:

- `gh` 2.49 or later, signed in (older ones, such as Ubuntu's 2.46 package,
  have no `gh attestation`), plus `minisign`, `git`, `tar` and `unzip`.
- GoReleaser at exactly the version `release.yml` pins (`go install
  github.com/goreleaser/goreleaser/v2@v2.18.2`); the script refuses another.
- Any Go: the rebuild runs with `GOTOOLCHAIN` set to the version the tag's
  `go.mod` names, as the workflow's `setup-go` does, so Go downloads that
  toolchain if needed.

The rebuild runs in a fresh clone at the tag, not a `git worktree`: Go stamps
no VCS information (module version, `vcs.revision`) in a worktree, so such a
build differs from the release. Rehearse before a real release, or check one
someone else published, with `-check`, which runs the download, provenance
and rebuild steps and signs nothing:

```sh
scripts/sign-release.sh -check v0.6.0
```

**Rotating the key.** Add the new public key to `releaseKeys`, keep the old one,
and release that build signed with the old key. From the next release on, sign
with the new key and point both install scripts at it; remove the old key from
`releaseKeys` once enough users have updated. A binary trusts exactly the keys
it was built with, so a lost key can only be replaced through a release signed
with a key that binary already trusts, or by reinstalling with the install
script.

**If the key leaks,** anyone holding it can sign a release that existing
binaries accept. Ship a release, signed with the leaked key one last time,
whose `releaseKeys` holds only a new key, and say in its notes that users must
update, or reinstall with the install script, before the next release.

## Issues and pull requests

- Use issues for bugs, feature requests and design questions; report security
  problems privately as described in [SECURITY.md](SECURITY.md).
- Keep pull requests focused on one change, with tests for new behaviour.
- Update the relevant docs (`README.md`, `docs/`, `AGENTS.md`) when behaviour
  changes.

## License

By contributing, you agree that your contributions will be licensed under the
Apache License 2.0, and your sign-off certifies that you may submit them (see
[Sign-off](#sign-off)). The name is covered separately by
[TRADEMARKS.md](TRADEMARKS.md).
