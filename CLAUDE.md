<!-- >>> githints (managed) -->

@AGENTS.md

<!-- <<< githints (managed) -->

## Working on githints itself

The rules above are for *using* the githints tools; they apply here too, since
the repo tracks its own development. This section is about changing the code.

See `CONTRIBUTING.md` for project layout, code style, and commit conventions
(Conventional Commits), and `docs/architecture.md` for the data model and
integrity design.

### Verification gate

Run all of these before claiming a change works:

```sh
gofmt -l .            # must print nothing
go vet ./...
go test -race ./...
golangci-lint run ./...
govulncheck ./...
```

`-race` requires cgo, which requires a C toolchain. On Windows the Go
distribution alone is not enough and neither is clang plus the Windows SDK —
`vcruntime.h` ships with the MSVC toolset, and cgo wants a GCC-style driver.
A self-contained mingw-w64 works:

```sh
winget install BrechtSanders.WinLibs.POSIX.UCRT
```

Tests shell out to the real `git`, so it must be on `PATH`. In a test
repository where `init` installed the hooks, every `git commit` must pass
`-c core.hooksPath=` + `os.DevNull` and call `hooks.HookRun` itself: the hooks
run `os.Executable()`, which is the test binary, so one commit with hooks on
reruns the test, which commits again, until the machine runs out of processes
(it took a WSL instance down). Tests that need a
file symlink skip on Windows without Developer Mode; directory links fall back
to a junction (`mklink /J`), which needs no elevation. Two tests run the `go`
tool: `TestHistoryRewritesKeepVerifyClean` builds the binary so git can run the
real hooks (`-short` skips it), and `TestOnlyUpdateImportsNetHTTP` runs
`go list`. No test reaches the network: `internal/update` is tested against an
`httptest` TLS server. Do not let a test depend on `githints` being on `PATH`;
CI has none, and a missing hook binary is a `doctor` failure there but only a
warning on a machine with githints installed.

### Invariants that must not regress

Each of these is load-bearing and easy to undo by accident. There is a test for
every one; if you find yourself deleting or weakening one of those tests, stop.

- **Only `githints update` touches the network.** `internal/update` is the one
  package that imports `net/http` (`TestOnlyUpdateImportsNetHTTP`), and nothing
  calls it from a hook, the MCP server, `doctor`, `brief`, `init` or `upgrade`.
  It accepts https to GitHub hosts only, re-checks every redirect, caps every
  read, and installs nothing that fails the release checksum or whose
  `checksums.txt` lacks a minisign signature by a key in `releaseKeys`. The
  verifier is standard library only (`crypto/ed25519`, legacy `-l` signatures);
  the install scripts' `RELEASE_KEY` must be one of `releaseKeys`, and
  `.goreleaser.yml` keeps `draft: true` until `scripts/sign-release.sh`
  publishes (`TestScriptsAndReleaseConfigAgreeOnSigning`).
- **Nothing but JSON-RPC on stdout in `serve` mode.** A stray `fmt.Println`
  anywhere reachable from `internal/cli/serve.Run` corrupts the framing for every client.
  Diagnostics go to stderr.
- **The unrecorded-edit reminder lives in the tool result, as its own content
  block.** Appending it to a tool's text would break tools that return JSON
  (`get_dependency_graph`). Files dirty when the server started are named
  only once their size or modification time changes, `record_*` calls drop the cached answer (and any check they overlap),
  git runs at most every `reminderEvery` and never under the reminder's lock,
  and a failed check keeps the last answer. `TestUnrecordedReminderThroughTheServer` drives it with real
  git, on and off.
- **Every MCP tool declares all three annotations.** mcp-go's `NewTool`
  defaults `destructiveHint` and `openWorldHint` to true, so a tool that sets
  nothing tells clients it may destroy data over the network; the first cut of
  annotations did exactly that for the append-only writes, and a test that only
  built the server missed it. `TestToolAnnotations` checks every tool, and only
  `record_note` is destructive.
- **The instructions, the `AGENTS.md` block and the skill name every tool.**
  Some clients show only one of them
  (`TestInstructionsAndAgentsBlockNameTheSameTools`); a new tool goes into all
  three: `managed.agentsBlock`, the `instructions` constant and
  `skills/githints/SKILL.md`. The skill follows the Agent Skills spec (name
  equals its directory, description at most 1024 bytes; VS Code drops one that
  breaks it silently), stays plain ASCII and never mentions `githints update`
  or a URL (`skills/skills_test.go`). It is written only with `setup -skill`,
  through an `os.Root` that refuses links, and `setup`, `upgrade` and `doctor`
  judge an installed copy with the same `mcpcfg.SkillCopies`; a `SKILL.md`
  whose front matter does not name the githints skill is never rewritten.
- **A client-derived `agent_id` is cut, never refused, and set before signing.**
  The recorder rejects an `agent_id` over 128 bytes before it strips control
  characters, so an unshortened client name would make every write from that
  client fail. `clientAgentID` cleans, trims on a rune boundary and drops a
  credential-shaped value (`TestClientAgentID`); an explicit `agent_id` wins.
- **`upgrade` and `doctor` judge staleness with init's own code.**
  `managed.Blocks` renders through the same `renderBlock` as `EnsureBlock`,
  hooks are compared with `managed.HookScriptFor`, and the index with
  `doctor.IndexRebuildReason`, so the two cannot disagree and `upgrade` never
  duplicates `init`. `upgrade` leaves a hook githints did not install and a
  file without a managed block alone. Both read the index through
  `index.OpenReadOnly`: `index.Open` resets an index from another schema
  version, which made `upgrade -dry-run` empty it
  (`TestDryRunLeavesAnOldSchemaIndexAlone`).
- **A history rewrite leaves `verify` clean.** `commit_hash` is outside the HMAC
  and each anchor names its own commit; `TestHistoryRewritesKeepVerifyClean`
  runs amend, rebase, cherry-pick, a squash and `gc` through the real hooks.
  Re-pointing rows to rewritten commits would need new anchors beside the old
  ones; see the roadmap before trying.
- **Every diff handed to an agent is scrubbed.** `get_diff` and `githints
  diff` go through `secrets.DisplayDiff`, which runs `ScrubDiff` before
  truncating. It once ran only on an optional summarize path, so the default
  returned `.env` files verbatim.
- **`clock_tamper_warning` is inside the HMAC payload.** That is why
  `store.CheckClockTamper` runs in `recorder.prepare` *before* the row is
  signed, rather than inside `Insert`. Move it back and clearing the flag in
  the database becomes invisible to `githints verify`.
- **Signed text is valid UTF-8.** The HMAC payload is JSON, and
  `encoding/json` writes every invalid byte as `\ufffd`, so a byte edit inside
  invalid text verified clean. `store.ValidUTF8` runs before every signature
  (`InsertSigned`, `BatchRecord`'s loop), `ValidateFilePath` refuses a path
  that is not valid UTF-8, and `VerifyChain` reports a signed row that is not.
  `FuzzVerifyChainDetectsAnyByteChange` flips one byte of every signed column;
  a column added to the payload joins its `signedFields`. A writer that signs
  rows itself calls `ValidUTF8` first.
- **All githints-managed file I/O goes through `internal/safefs`.**
  `recorder.ValidateFilePath` is a lexical check and cannot see a symlink or a
  Windows junction. Hints are written through an `os.Root` opened on
  `.githints/` itself, not the repository root: anchored at the root, a
  committed relative link `.githints/up -> ..` let `record_change` overwrite
  `CLAUDE.md`. The incremental scan `Lstat`s through an `os.Root` (plain
  `os.Stat` followed links and indexed files outside the repo). `os.Root` also
  follows a link that stays *inside* the root, so `safefs.WriteFileIn` `Lstat`s
  the target and every directory on the way and refuses a link: `CHANGES.md ->
  store.db`, which a clone can ship in shared mode, used to destroy the change
  log on the next record. Every write into `.githints/` goes through it; do not
  add one that does not.
- **`verify` checks the Merkle anchors.** The HMAC chain cannot see deleted
  tail rows or a log re-signed with the salt; the notes in `refs/notes/githints`
  are the check, and nothing read them until v2 anchors. The per-commit root
  covers `commit_hash`; the whole-log root must not (pending rows are stamped
  later). Neither covers `hmac`/`prev_hmac`, so a salt rotation keeps anchors
  valid.
- **One escaper and one sanitizer: `internal/textsafe`.** Recorded text, file
  names and symbol names reach markdown, terminals, MCP output and the graph
  viewer only through it. Record-time sanitizing runs *before* the secret scan;
  a zero-width space used to hide a key from it. `clitest.Hostile` is the
  injection corpus, planted past the recorder by `clitest.PlantHostile`;
  `TestHostileTextStaysDataInEveryTool` and `...InEveryCommand` read it back
  through every MCP read tool and CLI read command. A new output surface joins
  them, and a new trick joins the corpus.
- **A note is a plain file or it is not read.** `internal/notes` `Lstat`s every
  note and the `notes/` directory itself. `safefs.ReadFileIn` follows a link that
  stays inside `.githints/`, so `notes/x.md -> ../store.db` would otherwise be
  indexed and served as a note. Notes are outside the HMAC chain, say so wherever
  they are shown, and are scanned for credentials *after* control characters are
  stripped and the raw tags *before* they are lowercased, and the index is never
  believed over the file (`Recheck`). A note with more than one hard link is
  refused too. `FuzzParse` and
  `TestSymlinkedNotesAreNotRead` exist for this; the front matter stays a
  hand-written subset, never a YAML library.
- **Compare identity, not paths, wherever a link could change the answer.** Since
  Go 1.23 `filepath.EvalSymlinks` does not resolve a Windows junction, so a
  resolved-path check passes `junction\x` where the junction points at
  `.githints/`. `os.SameFile` on the path and each ancestor does not care how the
  directory was reached. Anything that guards by location needs a Windows run.
- **An export is built from queries, never by copying `.githints/`.** That
  directory holds the salt, `repo-id` and the databases. `internal/export` writes
  only into a new or empty directory (`O_EXCL` through an `os.Root`), neutralizes
  CSV cells that would run as formulas, keeps every log string out of the DuckDB
  script, and puts no salt and no path of this machine in the manifest (an error
  message can name one, so the manifest uses fixed text).
  `TestExportContainsNoSaltAndNoMachinePaths` plants a salt and walks the pack.
- **State from a clone is refused.** A git-tracked `store.db`, `index.db` or
  legacy `.salt` is rejected and a tracked `repo-id` ignored; both databases
  open with `trusted_schema=OFF` through the DSN (an `Exec` reaches only one
  pooled connection).
- **git never runs a repository's drivers.** Diff and show calls pass
  `--no-ext-diff --no-textconv`. The hook script keeps the binary path in a
  single-quoted variable; Go's `%q` is not shell quoting.
- **The pre-commit hook fails a commit only for `errPrecommitBlocked`.** Any
  internal error is printed and the commit proceeds.
- **A repository can raise review risk, never lower it.** `review.rules` in
  `config.json` (which travels in clones) only adds classes, applied after the
  built-in default, so naming `internal/auth/**` or ordinary code `docs`
  changes nothing (`TestRepositoryRulesOnlyRaise`). githints computes the level
  a receipt records; the reviewer never supplies it. Turning review off is
  `GITHINTS_REVIEW=0`, environment only.
- **A review receipt is used once.** The post-commit hook stamps matching
  receipts (`ClaimReviewsTx`) *before* the anchor is written, so the anchor
  covers them, and a stamped receipt never applies again
  (`TestCommitUsesTheReceiptUp`). An approval never commits anything.
- **Only `init` creates `.githints/`.** Every other command goes through
  `core.OpenInitialized` (or `core.InitializedRoot`, when it needs no store)
  and refuses in an uninitialized repository. `TestCommandsRequireInit` walks
  the `commands` table: a new command is either checked there or exempted with
  a written reason.
- **Every `hash` argument is checked with `IsValidCommitish`** before reaching
  argv. In `ChangedFiles` and `DiffStat` the value lands *before* the `--`
  separator, so an unchecked one is parsed as a git option.
- **Caps stay enforced in Go**, not just declared in the tool schema:
  `recorder.MaxSummaryLen`, `MaxReasonLen`, `MaxAgentIDLen`, `MaxBatchSize`,
  `intArg` (an out-of-range MCP `limit`, `depth` or `max_nodes` is an error,
  as the CLI's `-limit` is), `store.MaxSearchQueryLen`, `maxSearchWords`, `maxSearchWordLen`,
  `maxSymbolNameLen`, `secrets.MaxDiffResultBytes`, `maxGraphNodesMCP`,
  `gitutil.MaxOutputBytes`, the `config.json` index ceilings, and in
  `internal/update` `maxArchiveBytes`, `maxChecksumsBytes`, `maxSignatureBytes`,
  `maxBinaryBytes`; `gitutil.MaxRangeCommits`.
- **`BatchRecord` is one transaction.** A partial batch leaves the caller
  unable to tell what landed.
- **The `commands` table in `internal/cli/cli.go` is the single source of dispatch.**
  `TestUsageMatchesCommandTable` keeps it in sync with `usageText`; that test
  exists because `githints render` was advertised while being unreachable.
- **Blanking preserves one output line per input line.** Everything downstream
  maps a matched line back to the source by index. Four separate bugs let an
  escape swallow a newline and shift every symbol below it;
  `FuzzBlankerLineCount` exists to catch the fifth.
- **An unknown language is skipped on the hook path, not fatal.**
  `config.json` travels in clones, so a repo naming a language an older binary
  lacks used to abort the incremental scan — and the hook only warns, so the
  commit succeeded while the index silently stopped updating forever.
  `FullScan` and `VerifyIndex` stay strict; both call sites say why.
- **A `keep_strings` detector rule must declare a `requires` (or
  `requires_any`) gate, and the gate is evaluated against the _code_ view.** Otherwise a rule matches its own
  shape inside any string literal: a Go raw string containing `r.Get("/x", h)`
  was reported as a route.
- **Framework detection is gated on imports, path or declared dependencies.**
  `class X(Model)` is the shape of every Python ORM; attributing one to the
  wrong framework is worse than not detecting it. A detector declaring no gate
  is rejected at load. Manifests (`package.json`, `composer.json`,
  `pyproject.toml`...) come from clones: `lang.Manifests` reads them through
  `safefs.ReadRepoFile` and treats one that does not parse as declaring nothing.
  Inside a multi-line statement, `requires` is checked on the lines the match
  itself spans, not anywhere in the statement (`TestGateIsCheckedOnTheMatchLine`,
  `TestWithinAndRequiresAny`).
- **Batched and per-path ignore checks must agree.** `resolveIgnored` replaced
  one `git check-ignore` per path (1.3ms each, three quarters of a full scan)
  with one pair of invocations. The two passes stay separate processes — which
  keeps `.githintsignore` subtract-only — and run concurrently with their results
  unioned, which equals running them in order because the second pass only adds
  ignores; a differential test pins the two implementations against each other.
  A full scan (and `index verify`) asks once for the whole tree instead:
  `listIgnored` runs `git ls-files -c -o -i --exclude-standard --directory` per
  pass, the same question `check-ignore --no-index` answers per path.
  `TestIgnoreListingMatchesPerPathChecks` pins it against the per-path check
  on a tree built to disagree (nested `.gitignore`, a negation, a force-added
  tracked file under an ignored directory). When the listing fails, the
  per-depth `ignoredDirs` answers, pinned by
  `TestIgnoredDirsMatchesPerDirectoryChecks`.
- **A scan's cost grows with what it covers, and the hook's with the commit.**
  One git process per directory was two thirds of a full scan.
  `TestScanCostModel` counts git ignore calls (two for a full scan, two for a
  hook run), checks that an unchanged rescan rewrites no note and that the hook
  recomputes no import keys; it counts rather than times, so it does not flake.
  Anything the hook does for every indexed file is a regression: it used to
  recompute every key (60 ms of 250 on Qt's source), compile every language's
  and detector's patterns (they compile on first use now: `lazyDetector`,
  `SpecParser.ready`), and walk the whole tree for TypeScript workspaces (now on
  the first package import, `TestWorkspaceWalkIsLazy`). Keep new per-file work out of process starts and out of the
  per-directory path, and keep detection inputs lazy (`DetectInput.Load*`): most
  files match no detector and should never be blanked for one. Measure before
  parallelizing: the render pool is capped at 4 (`maxRenderWorkers`) because
  12 workers gave the same wall time for 10% more CPU. Scans pace the GC at
  `GOGC=200` while they run (`beginScanGC`, reference-counted, never over a
  user's own `GOGC`): measured −17% CPU for ~10 MB more peak memory; 400 was not
  worth its memory. On a large tree that pacing kept three times the live heap,
  so a soft `scanMemoryLimit` (256 MiB) applies too, never over a user's
  `GOMEMLIMIT` or a lower limit: Qt's source peaked at 270 MB instead of 480. Worker pools go through `inParallel` (a bounded pool whose
  workers claim indexes with an atomic counter); a channel per item measured 12%
  slower. The per-file goroutine in `parseWithTimeout` stays: it is the
  `parse_timeout_ms` guarantee and the parser-panic recovery, for ~2 ms a scan.
  The blanker is the hot loop on a large tree (half the CPU on Qt's source):
  it checks delimiters only at bytes in `Blanker.opens`, and
  `TestOpensTableIsOnlyAShortcut` pins its output to the check-every-byte form.
- **A full scan renders notes from memory while SQLite stores the rows.**
  `memoryNotes` must group and order rows exactly as the hook's per-file
  queries do (`dbNotes`: `SymbolsForFile`, `FacetsForFile`, `ImportsForFile`,
  `FilesImporting`), and list the files `AllIndexedFiles` would, or a note would
  change on the next commit that touches its file for no reason.
  `TestBulkAndPerFileNotesAreIdentical` pins it over every pack sample; change
  an `ORDER BY` there and `memoryNotes` with it.
  Only `INDEX.md` reads back from the database, after both finish.
- **Judge a speed change by interleaved end-to-end runs, not a micro-benchmark.**
  Keeping an `os.Root` open per note directory made an isolated render
  benchmark 46% faster and a real `githints index` about 30 ms slower; it was
  reverted (see the `safefs.Writer` comment). Alternate old and new binaries
  over several rounds of `githints index --force` before keeping one.
- **`setup` touches only githints' own entry.** Other servers are kept, an
  existing githints entry changes only with `-update`, JSONC is never rewritten,
  Codex's TOML is only appended to (and carries no `type`: Codex rejects unknown
  fields), and global configs are written only when the client is named, under
  a per-repository name, after a one-time backup.
- **The graph viewer cannot run file names or reach the network.** Its CSP is
  `default-src 'none'` with the inline script and style pinned by hash, graph
  data is a non-executed JSON block, and the viewer uses `textContent` only.
  `FuzzExportersEscape` covers the HTML and Mermaid outputs.
- **Stored import keys must follow what they derive from.** The hook stores
  the keys of the files a commit touched (`file_keys`) and looks every other
  key up. A key can also change when a project file changes (`go.mod`,
  `Cargo.toml`, `composer.json`, `pyproject.toml`...), so `importKeyFiles` and
  the specs' `import_path_root_markers` (`Registry.AffectsImportKeys`) must
  name every file an `ImportPath` reads; a commit touching one recomputes them
  all. A new key style that reads a new file adds it there.
  `TestStoredKeysTrackEveryChange` compares the stored keys with a full
  recomputation after each kind of commit, and `index verify` reports a stale
  one as drift.
- **A full rebuild is one transaction.** `Store.rebuild` clears, inserts and
  writes the metadata together, so a reader never sees an empty index, and
  drops the secondary indexes for the insert (`rebuildIndexes`, kept equal to
  the schema by `TestRebuildIndexesMatchSchema`): add an index to the schema
  and to that list together.
- **Embedded packs are validated by tests, not at load.** Specs and detectors
  compile on first use, so a broken embedded pattern would surface only in a
  scan; `TestEmbeddedSpecsAreValid` and `TestEmbeddedDetectorsAreValid`
  compile every one. A spec a repository supplies in `.githints/langs/` is
  still validated, and compiled, when it loads.
- **Bump `index.ResolverVersion` when stored import keys change meaning.** The
  hook rescans only changed files, so old and new keys would mix silently.
- **Scan results are merged in walk order.** Parsing runs across a worker pool;
  each worker writes to its own slot and nothing is appended concurrently. The
  read paths sort in SQL, so notes were never at risk, but insertion order is,
  and a test asserts rows were written in walk order.

### Conventions specific to this codebase

- **Keep `CHANGELOG.md` current.** A user-visible change (a command, an MCP tool, a
  format, a behavior, a fix, a security fix) gets a line under `Unreleased`, and
  anything an upgrade needs from the user goes under "Upgrade notes". Release notes
  are built from commit subjects, so a large change committed as one `feat:` is a
  single line there; the changelog and the tag body carry the detail.

- Tests use the standard library `testing` only — no testify, no fixtures,
  despite testify appearing in `go.sum` as a transitive dependency.
- Return errors; don't panic. `integrity.ComputeHMAC` and `MerkleRoot` return
  errors precisely because they also run inside the commit hook, where a panic
  is an uncaught crash mid-commit.
- Deliberately ignored errors are written `_ =` or `x, _ :=` with a comment
  saying why. `.golangci.yml` excludes only the idiomatic `defer Close()` and
  `fmt.Fprint*` cases.
- `internal/secrets` holds the single credential-pattern list. It exists
  because that list used to be duplicated in two packages; do not
  reintroduce a second copy. A prefixed pattern starts with `notInWord`, or
  it matches inside identifiers (`task_live_...` read as a Stripe key). A new
  pattern gets a sample in `clitest.Credentials` (`TestCredentialCorpus`
  fails for a pattern no sample matches), and a false positive found in the
  wild goes into `clitest.NotCredentials`.
- `internal/mcpserver` is the only package that imports `mark3labs/mcp-go`.
  Keep it that way, and read arguments through the library's
  `req.RequireString` / `GetString` / `GetInt` / `GetBool` / `GetArguments`
  helpers rather than indexing `Params.Arguments` — it is typed `any`, and the
  helpers coerce string-encoded numbers that some clients send.
- `internal/index` is a derived cache, not part of the integrity-verified
  changelog. It may be rebuilt at any time and must never be trusted as an
  audit record.

### Dependency pins

`mcp-go` is at `v1.10.x` (see `go.mod`). It was on a pre-release for a long time and its API
moved between them, so treat an upgrade as a real change with its own commit
rather than a routine bump: build it, run the gate, and start the server to
confirm `tools/list` still answers.

`go.mod` requires Go 1.26.12. The floor exists to keep the standard-library CVEs
out of release binaries — CI builds from this directive, so lowering it would
ship against a vulnerable stdlib. `os.Root.MkdirAll`/`WriteFile`, which
`internal/safefs` depends on, arrived in 1.25.

### Cross-client support

githints must work in Claude Code, Pi, opencode, Codex CLI, and any other MCP
client. When changing the server, remember:

- **`AGENTS.md` is the canonical file for agent rules.** opencode, Codex,
  Gemini CLI, Pi and most other agents read it. `githints init` also writes a
  managed `@AGENTS.md` import into `CLAUDE.md`, which is how Claude Code gets the
  same rules; keep writing both.
- Where things belong: rules every agent working in a repo must follow go in
  `AGENTS.md`; Claude-specific guidance and guidance for developing githints
  itself go in this file below the managed block; documentation for people using
  githints goes in `docs/usage.md`, and design in `docs/architecture.md`.
- `setup` writes each client's config from `mcpClientList` in
  `internal/cli/mcpcfg/mcpcfg.go`, verified against vendor docs. When a client changes its
  format, change the table and `TestClientEntryShapes` together.
- Tool descriptions and the `instructions` string are the only guidance some
  clients ever show. Keep them accurate when behavior changes, and within the
  size budget in `TestToolDescriptionsStaySmall` (about 5% above what they
  measure; raise it deliberately, not to make a test pass).
- Use only what every client handles: plain text content blocks (the reminder
  is one more of them), standard tool annotations, and `clientInfo` from
  `initialize`. Client names differ (`claude-code`, `opencode`,
  `codex-mcp-client`, `gemini-cli-mcp-client`...); nothing may depend on one.
- Don't enable `server.WithInputSchemaValidation`: it would reject the
  string-encoded numbers the `cast`-based helpers exist to tolerate.
