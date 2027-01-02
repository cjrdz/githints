# Changelog

All notable changes to githints. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/). Releases before this
file are described on the [releases page](https://github.com/cjrdz/githints/releases).

Versions are tagged from `main`; see [CONTRIBUTING.md](CONTRIBUTING.md#cutting-a-release).

## Unreleased

### Changed

- A refused `githints anchors push` or `fetch` now says which case it is. It
  fetches the remote's anchors into `refs/notes/githints-remote` and compares
  them: the remote is ahead (fetch, then push), both sides have anchors on
  commits this repository has (the `git notes merge` command), or the remote's
  name only commits that are not here. In that last case it prints commands to
  archive and replace them with `--force-with-lease`. It never forces anything
  itself. Before, it always suggested `anchors fetch`, which cannot resolve
  diverged anchors.

## [0.7.1] - 2027-01-01

### Added

- The repository is a Claude Code plugin marketplace. Its `githints` plugin
  bundles the agent skill and the MCP server entry:
  `claude plugin marketplace add cjrdz/githints`, then
  `claude plugin install githints@githints --scope project`. It needs the
  `githints` binary on `PATH` and `githints init` in each repository.
- `doctor` counts the plugin, enabled in the project's `.claude/settings.json`,
  as a registration, and warns when `.mcp.json` registers githints too (Claude
  Code would start it twice) or when no `githints` is on `PATH` for it.

### Fixed

- A revert the commit hook detects no longer hides why the change failed. When
  an agent recorded a `failed` (or any) outcome with a note and then reverted
  the change, the brief, `githints log`, `query_changes` and the export showed
  only "Reverted by commit ...". They now show the agent's note after it, as
  "earlier". Nothing stored changes, so `githints verify` is unaffected.

### Changed

- The MCP server is built on mcp-go 1.10.0 (was 1.8.0). Tool names,
  arguments and annotations are unchanged.

## [0.7.0] - 2026-12-13

Releases are now signed: `githints update` installs only a release whose
`checksums.txt` carries the maintainer's offline minisign signature, and the
install scripts check it when minisign is installed. The workflow githints
asks of agents also ships as an [Agent Skill](docs/usage.md#the-agent-skill)
(`githints setup -skill`). `doctor` shows how much recent work agents
described, and `verify -require-recorded` can fail a push or a release on
commits no agent described. A prompt-injection corpus, a credential corpus
and a tamper fuzz test found and fixed gaps in output cleaning, key
detection and the signature over text that is not valid UTF-8. Contributions
now need a DCO sign-off, and the githints name has a trademark policy.

### Added

- An [Agent Skill](docs/usage.md#the-agent-skill), `skills/githints/SKILL.md`,
  carrying the workflow `AGENTS.md` describes. `githints setup -skill` installs
  it where the named clients read skills (`.claude/skills`, `.agents/skills`,
  `.github/skills`, `.kiro/skills`, `.junie/skills`); `upgrade` refreshes a
  copy an older githints wrote and `doctor` reports a stale one. A file
  githints did not write is never touched.

- `githints doctor` has a `recording` line: over the last 20 recorded commits,
  how many changed files an agent described and how many only the hook noticed,
  with the describing agents counted by name (a client's version dropped). It
  is information, never a warning. See
  [Troubleshooting](docs/usage.md#troubleshooting).

- A `NOTICE` file, shipped in every release archive and native package beside
  `LICENSE`, and a [trademark policy](TRADEMARKS.md): the code is Apache-2.0,
  the githints name is not, and modified builds must be renamed.
- Contributions now need a DCO sign-off (`git commit -s`), checked on every
  pull request; see [CONTRIBUTING.md](CONTRIBUTING.md#sign-off).
- A prompt-injection corpus: forged headings and entries, terminal escapes,
  bidi and zero-width characters, HTML, links and a fake reminder line, planted
  in the store, the index, notes and a commit subject, then read back through
  every MCP read tool and CLI read command and the markdown githints writes.
  It found the gaps fixed below.
- A fuzz test that changes one byte of any signed column of any row (a change,
  an outcome and a review receipt) and expects `githints verify` to report it.
  It found the UTF-8 gap fixed below.
- `githints verify -require-recorded=RANGE` also fails when a commit in the
  range has no file an agent described: one only the commit hook noticed, or
  one made with the hooks off. Opt-in, for a `pre-push` hook or a release
  check; an amended or rebased commit is matched to its original by
  `git patch-id`, and bot commits are skipped. See
  [Requiring that agents described the work](docs/usage.md#requiring-that-agents-described-the-work).
- A credential corpus (`clitest.Credentials`, `clitest.NotCredentials`): every
  known key shape in ten contexts, and ordinary text that resembles one, run
  through the secret scan, diff redaction, the pre-commit check, change and
  outcome records, and notes. Every pattern must be matched by a sample.

### Security

- Built with Go 1.26.12 (the `go.mod` floor), which fixes three `net/http`
  client vulnerabilities (GO-2026-7049, GO-2026-7051, GO-2026-7052).
  `githints update`, the one command that makes HTTP requests, reaches them.

- File, framework and facet names from the indexed repository now pass through
  the same cleaning as recorded text in `find_facets`, `githints index facets`
  and `githints index status`, and in the dependency graph's JSON and HTML
  viewer (`get_dependency_graph`, `githints index graph`). A file name with a
  newline could start a line of its own in `find_facets`, and the graph's JSON
  carried bidi and zero-width characters through as they were.
- `githints verify` cleans the paths and problems it lists.
- No hint is rendered for a path with control or invisible characters. The
  recorder already refused one, but a row written to the database directly, or
  a file name git reported, produced a file under `.githints/` named with it.

- Recorded text is made valid UTF-8 before it is signed, and `githints verify`
  reports a signed row that is not. The signature is taken over JSON, which
  writes every invalid byte the same way, so in text that was not valid UTF-8
  (a Latin-1 branch name, say) one invalid byte could be swapped for another
  without breaking the chain. Each invalid byte is now stored as U+FFFD, and a
  file path that is not valid UTF-8 is refused like one with a control
  character; the commit hook skips that file with a warning.

- More credential shapes are recognized wherever githints looks for them
  (records, notes, `get_diff` redaction, the pre-commit check): AWS temporary
  keys (`ASIA...`), GitLab personal access tokens, npm tokens, Slack app-level
  tokens and OpenAI service-account and admin keys.

- `githints update` installs a release only if its `checksums.txt` is signed
  with the maintainer's offline minisign key, checked against public keys
  built into githints. `checksums.txt` comes from the same place as the
  archive, so before this a changed release could pass the checksum check. The
  install scripts check the signature too when minisign is installed. Releases
  are published as drafts until they are signed.

### Upgrade notes

- **From 0.6.0:** `githints update`, then `githints upgrade` in each tracked
  repository, and restart your MCP clients so they run the new server. Nothing
  in the store or the index changes format. To add the skill:
  `githints setup -skill -clients=<your clients>`.
- **Coming from 0.4.0 or older?** Reinstall once with the install script or
  your package manager; see [Upgrading](docs/usage.md#upgrading).
- `githints update` will not install a release from before v0.7.0: none of
  them is signed. To go back to one, use the install script with
  `GITHINTS_VERSION`.

- `githints verify` reports a row that holds text which is not valid UTF-8,
  with the problem "signed text is not valid UTF-8". githints never wrote one
  from an MCP client (JSON arguments are always valid UTF-8); it can come from
  a CLI argument, a branch name or a file name in another encoding. The row is
  still correctly signed: the report says one of its bytes could be changed
  undetected. `githints salt rotate` refuses to re-sign the log while it is
  reported, unless run with `-force`.

### Changed

- mcp-go 1.8.0 (from 1.6.0) and modernc.org/sqlite 1.64.0 (from 1.62.0). The
  tools, their arguments and annotations are unchanged.
- Release builds are drafts until signed; see
  [CONTRIBUTING.md](CONTRIBUTING.md#signing-releases).

### Fixed

- A credential prefix inside a longer word no longer reads as a key: a summary
  naming `task_live_...` was refused as a Stripe key, `task-ant-...` as an
  Anthropic key and `laughs_...` as a GitHub token, and the pre-commit check
  flagged the same lines. Each prefix must now start the text or follow a
  character that cannot continue a word.
- `githints render` no longer stops at the first hint it cannot write (on
  Windows, a name with `:` or `<`): it reports each one, renders the rest and
  `CHANGES.md`, then exits with an error.

## [0.6.0] - 2026-11-22

Fixes from a review of 0.5.0 and from running `githints update` for real on
Linux and Windows: a second update on Windows with an MCP server running, a
permission error with no way forward, a dry run that could empty the index,
and reminders that missed edits or held up tool calls. MCP tools now refuse an
out-of-range `limit` instead of shrinking it, `doctor` checks that each MCP
config still starts this githints, and release builds are reproducible with
every package attested. There is now a [threat model](docs/threat-model.md)
and a [CI check for anchors](docs/usage.md#checking-anchors-in-ci).

### Upgrade notes

- **From 0.5.0:** `githints update`, then `githints upgrade` in each tracked
  repository, then restart your MCP servers (`upgrade` asks you to). From 0.4.0
  or older, reinstall once; see the 0.5.0 notes.
- **MCP clients that send a `limit` above 500** (or `depth`, `max_nodes` past
  their maximum, or 0) now get an error instead of a shortened answer. Agents
  that follow the tool schemas are unaffected.
- **`githints diff` refuses in a repository without `githints init`,** like
  every other command but `init`.
- **On Windows, 0.5.0 still performs this update.** If you already ran
  `githints update` on 0.5.0 while an MCP server was running, stop the server
  before updating to 0.6.0, or the update fails with "Access is denied"
  (0.6.0 handles this itself from then on). In Windows PowerShell 5.1, write
  `-version v0.6.0` with a space.

### Added

- `githints doctor` reads the command in each project MCP config githints is
  registered in and warns when it cannot start this githints: an absolute
  path that is gone (the binary moved or was reinstalled elsewhere), one that
  is a different githints, or a bare `githints` with none on `PATH`. The fix
  it names is `githints setup -update`. `upgrade` runs `doctor`, so it says so
  too.

### Security

- A client name over 128 bytes was cut to length before the credential scan,
  so a key straddling the cut no longer matched and its first part was stored
  as the row's `agent_id`. The full name is scanned before cutting too.
- `githints update` installed the first top-level `githints` entry in an
  archive and ignored the rest. An archive with two such entries, or one that
  is a link, is now refused, so what is installed cannot depend on entry
  order. (The checksum already ties the archive to the release; this closes
  the gap inside it.)
- Release tags with empty pre-release parts (`v0.5.0-rc..1`, `-rc.`) are no
  longer accepted as versions.
- Release builds are reproducible (`-trimpath`, the commit's timestamp instead
  of the build's), the `.deb`, `.rpm`, `.apk` and Arch packages get
  build-provenance attestations like the archives, and a pre-release tag
  publishes as a pre-release, never as "Latest".

### Changed

- MCP tools reject a `limit`, `depth` or `max_nodes` outside the range their
  schema declares (for example `limit` 1 to 500) instead of quietly clamping
  it, so `limit=1000` is an error rather than 500 rows. This matches the CLI's
  `-limit` and the "never a silent truncation" rule in `AGENTS.md`; an
  omitted value still takes its default.

### Fixed

- `githints upgrade` repointed githints' hooks in a hooks directory committed
  to the repository (`core.hooksPath` set by husky, lefthook or a committed
  `.githooks/`), which `init` refuses without `-force` because it commits this
  machine's binary path for everyone. `upgrade` now leaves those hooks alone
  and says so.
- `githints diff` ran in a repository where `githints init` never ran; like
  every other command but `init`, it now refuses there.
- MCP errors for a missing notes or structural index said only "not
  available"; they now say what to run (`githints index`, `githints doctor`)
  and that the server needs a restart afterwards.
- `index.db` set `synchronous=NORMAL` on one pooled connection only; it is now
  part of the connection string, like `store.db`'s pragmas.
- `doctor` and `upgrade` called a managed block in `AGENTS.md`, `CLAUDE.md` or
  `.gitignore` out of date when only the whitespace around it differed (extra
  blank lines at the end, no final newline). Only the block itself is compared
  now.
- On Windows, a second `githints update` failed with "Access is denied" while
  an MCP server still ran the binary the first update moved aside
  (`githints.exe.old`). The running binary now moves to the next free name
  (`githints.exe.old-1`, ...), and every leftover is removed once nothing runs
  it.
- `githints update` into a directory you cannot write to (a root-owned
  `/usr/local/bin`, `Program Files`) stopped at "permission denied". It now
  prints the `sudo` command to run (an elevated terminal on Windows) and how to
  reinstall into a directory you own.
- `githints upgrade -dry-run` and `doctor` reset an index written by another
  githints' schema version as a side effect of checking it, so a dry run could
  empty the index it was only meant to report on. They now open the index
  read-only and report it as needing a rebuild.
- The first `githints upgrade` in a repository asked you to restart MCP servers
  even when the binary that ran `init` was the one upgrading, so nothing had
  changed. `init` now records which githints set the repository up, and
  `upgrade` asks for a restart only when a different binary takes over.
- Windows PowerShell 5.1 splits an unquoted `githints update -version=v0.5.0`
  at the first dot, and `update` refused the stray `.5.0` with no
  explanation. It now says the shell split the flag and to write
  `-version v0.5.0`; the docs, the usage text and the downgrade message use
  that form.
- `githints update` messages: with `-version`, "up to date" and "newer than"
  name the requested release instead of calling it the latest; `-yes` outside
  a tracked repository says no upgrade ran instead of being ignored; and when
  the `githints upgrade` it runs afterwards fails, the error says the binary
  was updated rather than a bare "exit status 1".
- The unrecorded-edit reminder held a lock while `git status` ran (up to 3 s),
  so concurrent tool calls waited behind it; it no longer does, and `serve`
  no longer waits for git before answering `initialize`. A `git status` that
  failed made the reminder repeat a set it had already shown; it now keeps
  its last answer. `get_session_context`, whose brief lists uncommitted work,
  no longer carries the reminder.
- The reminder never named a file that was already dirty when the session
  started, even after the agent edited it; it now does once the file's size or
  modification time changes. It also counted only the newest 500 records, so
  in a long session an early record dropped out and its file was named again.
- `doctor` told you to run `githints init` for a hook githints installed that
  is out of date (written by an older githints, or pointing at a binary that is
  gone). The fix is `githints upgrade`, which repoints and rewrites those
  hooks; `init` is still named for a hook that is not installed.

## [0.5.0] - 2026-11-22

githints updates itself: `githints update` installs a checksum-verified release
and `githints upgrade` brings each repository's hooks, agent instructions and
index in line with it, while `doctor` says when one is out of date. Agents are
nudged to record well: rows name the MCP client that wrote them, tool results
mention files changed without a record, and the `AGENTS.md` block, the MCP
instructions and `githints record` share one set of rules. History rewrites are
tested against the real hooks and documented.

### Upgrade notes

- **From 0.4.0 or older, reinstall once.** `githints update` is new in this
  release, so an older binary does not have it. Install 0.5.0 the way you
  installed githints before (the install script, your package manager, or
  `go install github.com/cjrdz/githints@latest`), then run `githints upgrade` in
  each tracked repository. From 0.5.0 on, `githints update` does the install.
- **`githints update` uses the network; nothing else does.** githints used to
  open no network connections at all. `update` is now the one exception: it
  runs only when you type it, talks https to github.com and GitHub's
  release-asset hosts, and never runs from a hook, the MCP server, `doctor`,
  `brief`, `init` or `upgrade`.
- After this release, `githints update` followed by `githints upgrade` in each
  tracked repository replaces reinstalling and re-running `init` and `index`.
  A binary installed by a package manager or `go install` is updated there;
  `update` and `update -check` name the command to use.
- Run `githints upgrade` in each tracked repository once to get the rewritten
  `AGENTS.md` block; `doctor` warns until then.

### Added

- **`githints update [-check] [-version=TAG] [-force] [-yes]`.** Finds the
  latest release the way `install.sh` does, downloads this platform's archive
  and `checksums.txt`, refuses on a mismatch or a missing entry, checks the new
  binary runs and reports the expected version, then replaces the running one
  by rename (on Windows the old one is kept as `.old` until the next run). It
  refuses to replace a binary owned by a package manager or `go install`,
  never downgrades without `-version` and `-force`, and prints the
  `gh attestation verify` command for build provenance. `-check` exits 0 when
  up to date, 10 when an update is available, 1 on error (2 stays a usage
  error, so a mistyped flag cannot read as "update available").
- **`githints upgrade [-dry-run]`.** Offline and idempotent: repoints githints'
  hooks at the running binary, refreshes the managed blocks in `AGENTS.md`,
  `CLAUDE.md` and `.gitignore`, rebuilds a stale index, runs `doctor`, and asks
  for an MCP server restart when the binary managing the repository changed. A
  hook githints did not install, or a file without a managed block, is left
  alone.
- **`doctor` warns about a stale setup**, each with `githints upgrade` as the
  fix: a hook that runs a different binary than the one running `doctor`, a
  managed block that differs from what this version writes, and a missing
  `.gitignore` block.

- **Writes name the client.** When `record_change`, `record_outcome` or
  `record_review` get no `agent_id`, githints records
  `client:<name>/<version>` from the MCP client's `initialize` request (for
  example `client:claude-code/2.1.0` or `client:opencode/1.0.0`), so rows from
  different clients can be told apart. The value is cleaned like any recorded
  text, shortened to the 128-byte cap rather than refused, and set before the
  row is signed. An explicit `agent_id` still wins.
- **A reminder about unrecorded edits.** After a successful MCP tool call other
  than the `record_*` tools, the result can carry one more text block:
  `[githints] 2 files changed this session without a record: a.go, b.go. Call
  record_change.` It lists files changed since the server started that have no
  record since then, leaves out files already dirty at session start, ignored
  files and `.githints/`, shows at most five names, repeats only when the set
  changes, and runs `git status` at most every two seconds. Turn it off with
  `"mcp": {"unrecorded_reminder": false}` in `config.json` or
  `GITHINTS_MCP_UNRECORDED_REMINDER=0`.
- **History rewrites are tested and documented.** A test with real hooks runs
  `commit --amend`, `rebase`, `cherry-pick`, an interactive squash and
  `git gc` and checks that `githints verify` stays clean through all of them.
  It does; what a rewrite does change (rows keep the old commit hash, replayed
  commits get fallback rows) is described under "History rewrites" in
  `docs/usage.md`.

### Changed

- **The `AGENTS.md` block `init` writes follows the agent loop** (start, check
  history, edit and record, test and record the outcome, review), says what a
  reason is for with a good and a bad one, asks for one record per file per
  logical change, and says what not to record (formatting-only edits,
  generated files, lockfiles). It is smaller than before. The MCP
  instructions carry the same rules, and a test keeps both naming every tool.
- **`githints record` shows the same hints as `record_change`** on its
  following lines, ending with the `githints outcome` command for the change.
- The size test for the instructions and tool schemas is set about 5% above
  what they measure (14.5 KB), down from a flat 16 KiB.
- Dependencies: `mark3labs/mcp-go` 1.4.0 → 1.6.0 and `modernc.org/sqlite`
  1.61.0 → 1.62.0. The tool list, annotations and stdio behavior are
  unchanged.

### Security

- Built with Go 1.26.11 (the `go.mod` floor), which fixes GO-2026-6859, an
  HTTP/1 server crash in `net/http`. githints runs no HTTP server, but
  `govulncheck` reaches the package and release binaries should not carry it.

### Fixed

- An index built only by the commit hook, never by a full `githints index`,
  was reported as built "by an older githints", by `doctor` and by the hook on
  every commit. `doctor` now says it was never fully built; the hook stays
  quiet about it.

## [0.4.0] - 2026-11-01

Searching the change log takes plain words, every MCP tool tells clients
whether it reads, appends or overwrites, `record_change` says when a record
is too thin to help the next reader, and the instructions follow the loop an
agent works in. The names replaced in 0.3.0 are gone.

### Upgrade notes

- **The names replaced in 0.3.0 are gone.** The MCP tools `get_file_history`,
  `get_recent_changes`, `search_changes`, `get_changes_in_range`,
  `record_batch`, `list_symbols` and `get_index_summary`, and the commands
  `history`, `recent`, `search`, `changes`, `status`, `rotate-salt`, `remove`
  and `mcp-config`, no longer answer. Running an old command prints what
  replaced it. Run `githints init` to refresh the managed block in `AGENTS.md`,
  and restart MCP servers so clients drop the old tools.
- **`query` takes plain words now.** `query_changes(query=...)` and `githints
  log -query` used to pass the text to FTS5 as a `MATCH` expression; now every
  word must appear (as a prefix, for words of three letters or more) and
  punctuation only separates words. A saved query that uses `OR`, `NEAR`, a
  column filter or quotes needs `raw=true` (`-raw`) to keep its meaning.

### Added

- **Plain-word search.** `auth-token`, `internal/auth/token.go` or a stray quote
  used to fail as FTS5 syntax or match the wrong thing; they now search for
  their words. A query is capped at 10 words of up to 64 bytes, the same limits
  as note search, and a query with no words is an error rather than the whole
  log. `raw=true` (`-raw`) keeps the FTS5 expression form.
- **Tool annotations.** Every MCP tool declares `readOnlyHint`,
  `destructiveHint` and `openWorldHint`, so clients can tell the read tools
  from the writes without asking: nine tools read, `record_change`,
  `record_outcome` and `record_review` only append, and `record_note` is marked
  destructive because `replace=true` overwrites a note. None reaches the
  network. Without them, mcp-go reported every tool as destructive and
  open-world.
- **Hints on `record_change`.** A recorded change can come back with advice,
  never a refusal: no reason, a generic summary ("Updated function", or the
  file name), or the same summary as the file's previous change. The hints end
  with the `record_outcome` call for that change id.

### Changed

- The MCP instructions are ordered as the loop an agent follows (start, check
  history, edit and record, outcome, review), give a good and a bad summary,
  say what a reason is for, and say what not to record (pure formatting,
  generated files, lockfiles), at the same size as before.
- `get_session_context` suggests `review_status` instead of `get_diff`, and
  says that the change count it reports was sampled when the session began.

## [0.3.0] - 2026-10-24

Risk-scaled review comes to githints: it says how deep a review a staged change
needs, from what the change touches rather than how big it is, and keeps a
signed, one-time receipt of the review. The MCP tools and CLI commands are
consolidated, the optional Ollama integration is gone (githints opens no network
connections), the pre-commit hook scans what a commit adds for credentials, the
Merkle anchors can be pushed, and the index understands shell, Helm, Ansible
and Terragrunt.

### Upgrade notes

- Run `githints index` once so existing YAML and Terraform files gain the new
  Ansible and Terragrunt links, and shell scripts are indexed.
- **MCP tools and CLI commands were consolidated; the old names keep working for
  one release.** `query_changes(file, query, since, until)` replaces
  `get_file_history`, `get_recent_changes`, `search_changes` and
  `get_changes_in_range`, and its arguments combine (a search within one file's
  history, after a date). `record_change(changes=[...])` replaces
  `record_batch`, `find_symbol(file=...)` replaces `list_symbols`, and
  `get_dependents()` with no file replaces `get_index_summary`. On the command
  line, `githints log` replaces `history`, `recent`, `search` and `changes`;
  `doctor` replaces `status` (and now counts the log); `salt rotate` replaces
  `rotate-salt`; `uninstall -keep-data` replaces `remove`; `setup -print
  -clients=NAME` replaces `mcp-config`. Run `githints init` to refresh the
  managed block in `AGENTS.md`, and restart MCP servers. The tool list an agent
  reads every session is about 10% smaller now and 25% smaller once the old
  names go.
- **The optional Ollama summarization is removed.** The `summarize` argument of
  `get_diff` and `get_recent_changes` is ignored, the `ollama` block of
  `config.json` is ignored (a file that still has one loads as before), and the
  `GITHINTS_OLLAMA_*` variables do nothing. githints opens no network
  connections. Diffs are still redacted on every path.

### Added

- **Risk-scaled review.** `githints review` and the `review_status` MCP tool
  say how deep a review the staged change (or the paths given) needs — low
  (none), medium (one lens) or high (risk, resilience, readability and
  reliability) — and why. The level comes from what changed, not how much: the
  path's class (docs and tests; code; security, CI, infrastructure, migrations,
  hooks, dependency manifests), the framework facets in it, how many files
  import it (15 or more is high), and whether a recent change to it failed or
  was reverted. Files that usually change with these but are not staged are
  listed to read first. `review.rules` in `config.json` can mark more paths as
  a class; it cannot lower a level. githints never runs the review or calls a
  model.
- **Review receipts.** `record_review` and `githints review record` sign a
  receipt (approved, escalated or inconclusive, with findings and the lenses
  covered) for exactly the staged tree into the change log. The commit of that
  tree uses it up and its Merkle anchor covers it; a used receipt never applies
  again, and `verify` checks each one against its commit. `review.gate` set to
  `warn` or `block` makes the pre-commit hook warn about, or stop, a high-risk
  commit without an approval that covers its level; `GITHINTS_REVIEW=0` turns
  review off. The brief lists receipts not yet used. Export packs carry the
  three new columns and a `reviews` view.

- **`githints anchors push|fetch [REMOTE]`** carries the Merkle anchors in
  `refs/notes/githints` to and from a configured remote (default `origin`),
  never forcing. Until they are pushed they protect history only on the
  machine that wrote them; `githints doctor` now warns about that, without
  contacting the remote.

- **The pre-commit hook looks for credentials in what a commit adds.** Each
  added line is checked against the credential shapes `record_change` refuses,
  after removing invisible characters that could split a key; the hook names
  the file and line, never the value. It warns by default;
  `GITHINTS_SECRET_BLOCK=1` stops the commit.

- **Why is this line here?** `query_changes(file, line)` and `githints log
  -file=F -line=N` name the commit that last changed the line (following
  renames), what was recorded for the file in it with its outcome, and the
  review receipt that commit used; a line changed in the working tree shows
  what is recorded for it so far.

- **Infrastructure in the index.** A `shell` language (`.sh`, `.bash`, `.zsh`,
  `.ksh`, `.bashrc`/`.zshrc`/`.envrc`...): functions and capitalised globals
  are symbols, and `source`/`.` of a relative path, or one built from `dirname
  "$0"` or `BASH_SOURCE`, links to the sourced file. Helm and Ansible detectors
  report `infra` facets for charts (`Chart.yaml`), templated objects in a
  chart's `templates/`, and Ansible plays and roles; `import_playbook`,
  `import_tasks` and `include_tasks` link the files they name. Terraform reads
  `terragrunt.hcl` and links its `source` and dependency `config_path`. These
  facets feed risk scoring, so a change to a chart or playbook is high risk.

### Changed

- The search query cap (500 bytes) is enforced inside the store's search
  itself rather than by each caller.
- `-limit` outside 1–500 is refused by every CLI command; `index facets`
  clamped it silently and `changes` had no maximum.
- `record_batch` and the post-commit hook look up the current branch once
  instead of once per row.

### Security

- The review gate checks a receipt's signature before trusting it: an approval
  written into `store.db` by hand is refused at commit time, not only reported
  by `verify` afterwards.
- The pre-commit hook printed staged file names to the terminal as they were;
  a name with an escape sequence could rewrite the screen.
- `get_dependents` and the index summary printed file and import paths from
  the index without neutralizing control characters; they now go through the
  same escaping as every other listing.

### Fixed

- `githints index` (and `index status`, `verify`, `facets`) created
  `.githints/` in a repository where `githints init` never ran. They now refuse,
  like every other command but `init`.
- `githints rotate-salt` read the change log before the transaction that
  re-signs it, so a change recorded in between (by a running MCP server) kept
  the old key and failed `verify` afterwards. A refused rotation also no longer
  leaves a staged `.salt.new` behind.
- **Security:** language specs in `.githints/langs/` were read through the
  directory without checking it: a clone committing `.githints/langs` as a link
  loaded specs from wherever it pointed. The directory, and `.githints/`, must
  now be plain directories.
- The post-commit hook gave every file in a repository's first commit an empty
  diff stat. It now reads the stats of the whole commit with one git process
  instead of one per file.

## [0.2.4] - 2026-10-17

The index now covers the common web, mobile and desktop stacks out of the box
(Python, JavaScript/TypeScript, PHP, Java, Kotlin, Swift, Dart, Ruby, C#, Rust,
C, C++, CSS, Sass and Less, and their frameworks), and the post-commit hook that
keeps it current costs about half what it did on a large repository.

### Upgrade notes

- **Run `githints index` once after upgrading.** New languages are indexed,
  import keys changed for Python, PHP, C# and Rust (`ResolverVersion` 5), and
  declarations whose body brace sits on the next line get their real line
  ranges. `githints doctor` and the hook say so until you do. Restart MCP servers
  so they serve the new binary.
- `index.languages` now defaults to `["auto"]`, every language the binary
  supports, instead of `["go"]`. A repository with no `config.json` indexes its
  Python, TypeScript, Rust and other files from now on. A `config.json` that
  lists languages is unchanged; a C project that lists them needs both `c` and
  `cpp`, since `.h` headers count as `cpp`.
- Run `githints index` again whenever a `package.json`, `composer.json`,
  `pyproject.toml`, `requirements*.txt`, `go.mod`, `Cargo.toml`, `*.csproj`,
  `Gemfile`, `pubspec.yaml`, `vcpkg.json`, `conanfile.txt`, `conanfile.py` or
  `CMakeLists.txt` changes: frameworks are detected from them, and the hook says
  so.
- **Obsidian output removed.** `githints index -obsidian`, the
  `index.obsidian_wikilinks` setting and `GITHINTS_INDEX_OBSIDIAN_WIKILINKS` are
  gone; use `githints index graph` (or `"graph_html": true`) for the graph. Drop
  `-obsidian` from any script: the flag is now an error. A `config.json` that
  still sets the key loads as before and the key is ignored. A
  `.githints/.obsidian/` folder left by an earlier version is no longer written
  and can be deleted.
- Facet changes that affect anything filtering `find_facets` results:
  - A route's detail is its HTTP method in upper case for every framework (`GET`,
    not `get` from FastAPI, Flask or chi).
  - Laravel routes are reported under the framework `laravel` (they were under
    `eloquent`, which now reports only models).
  - Spring models are named by their `@Entity` class (they were named by
    `@Table(name)`), and a class-level `@RequestMapping` is a prefix joined onto
    its methods' mappings instead of a route of its own.
  - chi's `r.Route("/x", func(r chi.Router) {...})` prefixes the routes inside it
    instead of being reported as a route (`r.Route("/x", namedFunc)` still is),
    and `r.Handle` / `r.HandleFunc` routes carry no method (they answer every
    one) instead of the detail `Handle`.
  - New facets: `controller`, `middleware`, `service`, `schema`, `command`,
    `infra` and `style`.
- Run `githints init` in each tracked repository to refresh the managed
  `AGENTS.md` block, which now tells agents to ask the index before reading
  files (MCP clients get the same line from the server's instructions).
- An index built by an earlier version has no stored import keys. The first
  post-commit hook after upgrading computes and stores them, so that one run
  takes as long as before; later runs look them up.

### Added

- **Framework packs.** Language specs and framework detectors live together in
  `internal/index/lang/packs/<language>/` (`language.json`, `frameworks/`, `orm/`),
  each language with sample projects whose expected facets and import edges are
  checked as exact sets. The detector engine gained:
  - a `when_dependencies` gate on the packages a manifest at or above the file
    declares;
  - multi-line matching: a decorator or route call split over lines is found and
    reported at the line it starts on;
  - path rules (`path_pattern`, `name_style: "route"`) for file-based routing;
  - route prefixes declared in the same file, joined onto each route;
  - `lookahead`, `within`, `requires_any`, `path_exclude`, `name_exclude`,
    `unless_imports`, `inside` / `inside_children`, a static `detail`, prefix
    scopes (`statement`, `block`, `indent`) with `parent` chaining, and the
    `flat` and `segments` name styles.
- **Python frameworks.** FastAPI routes include their `APIRouter(prefix=...)`, and
  `api_route`, `add_api_route`, WebSocket routes and `add_middleware` are found;
  Flask routes include their `Blueprint(url_prefix=...)`; pydantic models and
  SQLModel classes without `table=True` are `schema`, SQLModel tables are `model`;
  Django REST Framework, Celery tasks and Django management commands.
- **JavaScript and TypeScript frameworks.** Next.js (app and pages routers,
  route handlers, middleware), Nuxt (pages, server routes, middleware), Vue
  (every `.vue` file is a component; Vue Router routes), Angular (components,
  directives, services, routes), Svelte and SvelteKit, Astro, React without an
  `import React`, React Router (in code, `routes.ts` and Remix flat routes), Expo
  Router, Electron IPC handlers, Express, NestJS, Fastify, Hono, Elysia,
  `Bun.serve` routes and tRPC procedures; TypeORM, MikroORM, Sequelize, Drizzle,
  Mongoose, Zod, Knex migrations, Prisma Migrate and BullMQ workers.
- **PHP frameworks.** Laravel (routes with `Route::prefix`/`group` nesting,
  resources, controllers, service providers, form requests and API resources,
  queued jobs, middleware, migrations, Artisan commands), Symfony (`#[Route]`
  with the class-level prefix, controllers, form types, Messenger handlers,
  console commands), CodeIgniter 4 and 3; Eloquent and Doctrine. PHP files get
  dependency-graph edges from composer's PSR-4 map.
- **Go, Java, C# and Rust frameworks.** Go: `net/http` (Go 1.22 method patterns),
  Gin, Echo, Fiber, gorilla/mux, chi `Route` groups, cobra commands. Java: Spring
  class prefixes, controllers, services, repositories, `@Entity` models,
  `@Scheduled` jobs. C#: ASP.NET Core controller and minimal-API routes
  (`MapGroup` prefixes), controllers, middleware, registered services,
  background services, Entity Framework. Rust: Axum, Actix Web (with
  `web::scope`), Rocket, Tauri commands, Diesel and SeaORM. C# files get graph
  edges by namespace and Rust files by crate module path.
- **Kotlin, Swift, Dart and Ruby.** Four new languages with graph edges: Kotlin by
  declared package, Swift by Swift Package Manager module, Dart through
  `pubspec.yaml` package imports, Ruby through `require` and `require_relative`.
  Frameworks: Android (Activities, Fragments, Compose screens, ViewModels, Room,
  WorkManager, Navigation routes), Ktor, Spring in Kotlin; SwiftUI, UIKit/AppKit,
  SwiftData, Core Data, Vapor and Fluent; Flutter (widgets, Cubit/Bloc and
  ChangeNotifier state), GoRouter, shelf, Drift; Rails (routes with `namespace`
  and `scope`, models, controllers, Active Job and Sidekiq jobs, migrations, rake
  tasks) and Sinatra.
- **C, C++ and CMake.** Headers link by `#include`, searched beside the
  including file and in each directory above it and its `include/` and `src/`,
  so the usual layouts connect without the build's `-I` flags. Functions,
  prototypes, structs, typedefs, macros with a value, classes, enums, aliases,
  concepts, and members defined outside their class (named `Widget::paint`).
  CMake targets, options and functions, with `add_subdirectory` edges.
  Frameworks: Qt (widgets, item models, threads), Crow, Drogon, cpp-httplib,
  oat++ and Pistache routes, Drogon and oat++ controllers, and CMake custom
  targets and tests. `vcpkg.json`, `conanfile.txt`, `conanfile.py` and
  `CMakeLists.txt` count as manifests.
- **CSS, Sass and Less.** Stylesheets are indexed: class and id selectors,
  custom properties, `@keyframes`, Sass `$variables`, mixins, functions and
  placeholders, Less variables and mixins. `@import`, `@use` and `@forward`
  resolve as Sass does (partials, `_index`), and a script's
  `import "./app.css"` or CSS module import links to the stylesheet, through
  `tsconfig` aliases too. A new `style` facet records what a CSS framework is
  configured with: Tailwind v4 `@theme` tokens, `@utility`, `@custom-variant`,
  `@plugin` (daisyUI) and `@layer components` classes, Tailwind v3 and UnoCSS
  config files; Bootstrap, Bulma and Foundation `$variable` overrides in the
  file that imports them (and Bootstrap 3's Less `@variables`); `--bs-`,
  `--bulma-` and `--pico-` theme tokens; and where each framework is imported.
  styled-components and Emotion `styled.x` definitions are `component`s.
- **Dev-environment files.** Dockerfiles (base images and build stages),
  docker-compose services, GitHub Actions and GitLab CI jobs, Kubernetes objects,
  Terraform resources and modules (with module-directory edges), and Make targets
  are indexed, under the new `infra` facet (Make targets are `command`s). These
  files join the dependency graph only when an import links them; YAML lock files
  are skipped.
- **Graph viewer.** A layered layout (importers above what they import, cycles
  sharing a row, arrows on every edge) is the default, with the force layout one
  switch away; hovering previews a node's neighbourhood; test code is hidden by
  default (test files, test-only imports, and helpers only tests import); folders
  can be collapsed into one node each and opened in place; the header counts
  indexed files, what is shown, and what is hidden. The graph JSON marks test
  nodes and edges with `"test": true`.
- `githints index verify` reports stored import keys that no longer match the
  repository (`stale import keys`), as drift.

### Changed

- **The post-commit hook does work in proportion to the commit, not the
  repository.** On Qt's source (9,300 indexed files) a one-file commit went from
  about 270 ms to 130 ms over this release's development; on this repository it
  takes 58 ms, against 72 ms with 0.2.3. Each file's
  import key is stored when it is indexed and looked up, instead of every key
  being recomputed on each commit (a commit that changes a `go.mod`,
  `Cargo.toml`, `composer.json`, `pyproject.toml` or similar file still
  recomputes them all); language rules and framework detectors are compiled the
  first time a file of their language is seen, instead of all of them on every
  run; and the TypeScript workspace is walked only when a workspace package
  import is resolved.
- **A full index is about nine times faster.** This repository, indexing the
  languages 0.2.3 supported: 1.14 s with 0.2.3, 0.12 s now. Qt's source (9,300
  files, which 0.2.3 could not index): 4.2 s, with peak memory down from about
  480 MB to 270 MB over this release's development. Ignored paths come from one `git ls-files` per pass instead of
  a `git check-ignore` per directory; the database is rebuilt in one transaction
  with its indexes created after the rows go in, 100 rows per statement; notes
  render from the scan's results while the database is written, and unchanged
  notes are not rewritten; framework detection blanks a file and reads manifests
  only when a detector's gates pass; comment and string stripping checks for a
  delimiter only at bytes one can start with; Go files are parsed without object
  resolution. During a scan the garbage collector runs half as often and a soft
  256 MiB memory limit applies, unless you set `GOGC` or `GOMEMLIMIT` yourself.
- **A full rebuild is atomic.** A reader such as the MCP server could see an
  empty or half-written index between the old rows' removal and the new rows'
  commit, and a crash in between left one behind.
- Agents are told to ask the index before reading files to find code: the
  managed `AGENTS.md` block and the MCP server's instructions name
  `find_facets`, `find_symbol` and `get_dependency_graph` for it, and
  `find_symbol`'s description says how C++ members are named.
- `index.languages` accepts `"auto"` and defaults to it. A Python (FastAPI)
  repository used to index nothing, reporting only "unsupported files: N".
  `githints index` now names each supported language it skipped because it is
  not enabled, and `index languages` marks what `auto` enables.
- Removed the Obsidian wikilink mode for index notes and the
  `.githints/.obsidian/graph.json` preset, which every full scan wrote even with
  the mode off. The built-in graph viewer replaces both.

### Fixed

- A declaration whose body brace is on the line below its header (Allman style:
  the C# default, PSR-12 PHP classes and methods, and C++ after an initializer
  list) ended at the header, so its line range was one line long and a statement
  in its body shaped like a declaration could be indexed as one.
- A TypeScript or JavaScript side-effect import (`import "./polyfills"`,
  `import "./app.css"`, `import "bootstrap/dist/css/bootstrap.css"`) was not
  recorded: the import pattern required a name, brace or star after `import`.
- `from app.routers import items` linked only to the `app.routers` package, so the
  usual FastAPI wiring had no edge to `app/routers/items.py`. A member that is a
  module now gets its own edge, including over a parenthesized multi-line import.
- A route written over several lines (`@router.post(\n    "/",`) was not found.
- A route whose path is empty (`path("", views.index)`, `@app.get("")`) was dropped
  instead of being reported as `/`.
- chi reported any `.Get("...")` in a file importing chi as a route, so
  `r.Header.Get("Authorization")`, `r.URL.Query().Get("page")` and
  `http.Get("https://...")` showed up as routes; a chi path always starts with
  `/`, and now has to. `r.Method("GET", "/x", h)` was reported as a route named
  `GET`; it is now `/x` with the method, as is `r.MethodFunc`, including
  `http.MethodGet`-style constants. chi's `Query` verb is reported (as `QUERY`),
  and `r.Use(...)` as `middleware`. Checked against the REST example in chi's
  README and every route in chi's own `_examples`.
- A detector rule with `lookahead` could report a match a second time from the
  statement before it, cut short: Crow's `CROW_ROUTE(...)` with `.methods(...)`
  on the next line also came out as a GET route.
- `INDEX.md` printed the last-indexed time as a raw Unix timestamp.
- PHP 8 attributes (`#[Route(...)]`, `#[ORM\Entity]`) were blanked as `#`
  comments, so nothing could detect them.
- A PHP trait's `use HasFactory;` inside a class was recorded as an import.
- The Vue detector never ran on `.vue` files: it was declared for TypeScript only,
  and single-file components are their own language.
- A React component in a file that does not import React (the automatic JSX
  runtime, standard since React 17) was not detected, nor one wrapped in `memo` or
  `forwardRef<...>(...)`.

### Security

- `githints index verify` printed the names of stale notes and ghost files
  without escaping them, so a file name carrying terminal escape sequences
  reached the terminal as-is. They now go through the same sanitizer as every
  other name.

## [0.2.3] - 2026-10-16

### Upgrade notes

- **Upgrade every copy of githints that touches a repository, together.** Existing
  change logs, hints and Merkle anchors verify unchanged with the new version, and
  nothing needs migrating. The reverse does not hold once outcomes exist: a version
  that predates them reports outcome rows as `hmac does not recompute`, lists them
  as ordinary changes, and, if its post-commit hook runs, can claim them and write
  an anchor the new version then flags for good. Restart MCP servers after
  upgrading, run `githints init` so each hook names the new binary (`githints
  doctor` shows which one a hook runs), and export before going back to an older
  version.
- Run `githints init` in shared-mode repositories to update the managed
  `.gitignore` block: it now ignores `.githints/notes/` and `.githints/notes.html`.
- `notes/` is now a reserved directory for hints, like `index/`: a source file under
  a repository directory named `notes/` is still recorded, but its hint is skipped
  with a warning.
- Files with non-ASCII or unusual names are now recorded under their real names.
  Earlier versions stored git's quoted form (`"\303\251.txt"`), so agent records for
  such files were never attached to their commit. Existing rows are left as they are.
- MCP gains three tools (17 in total): `record_outcome`, `record_note` and
  `search_notes`.

### Added

- **Outcomes.** `record_outcome` and `githints outcome` record whether an earlier
  change worked, partly worked, failed or was reverted. Changes are listed with a
  `#id`, and the newest outcome shows beneath each change in history, the
  per-file hints and the brief. Outcomes are signed into the same HMAC chain and
  checked by `githints verify` (the target must exist, come earlier and have the
  same diff hash).
- **Automatic revert detection.** The post-commit hook marks changes `reverted`
  (labelled auto-detected) when a `git revert` really restored their files. The
  commit message is only a pointer: the tree must agree, so a forged message marks
  nothing.
- **Session brief.** `githints brief` and the end of `get_session_context` give a
  ranked, token-budgeted digest: failed attempts, uncommitted work, recent commits,
  blast radius from the index, co-changing files and notes.
- **Notes.** Markdown notes in `.githints/notes/` with a small front matter subset,
  `[[wikilinks]]`, FTS search, `record_note` / `search_notes`, `githints note`, and
  an offline `notes.html` viewer. Private and not integrity-checked.
- **Export pack.** `githints export -o DIR [-duckdb] [-no-notes]` writes
  `changes.jsonl`, `changes.csv`, `CHANGES-full.md`, per-file hints, notes, a
  `manifest.json` (sha256 of every file, the whole-log Merkle root and the verify
  status) and an optional DuckDB script.

### Changed

- The post-commit hook no longer calls Ollama. The `summarize` flags of `get_diff`
  and `get_recent_changes` are the only users; `source = 'llm'` rows from earlier
  versions still verify.
- `record_change` and `githints record` print the new change's id.
- `githints verify` counts changes and outcomes separately.
- Dependencies: `modernc.org/libc` 1.77.1 to 1.78.0 (indirect), and
  `goreleaser/goreleaser-action` 7.2.3 to 7.3.0 in the release workflow.

### Fixed

- Concurrent writers (the MCP server, the hook and the CLI) could sign against the
  same predecessor and fork the HMAC chain, and could be reported as a backwards
  clock. Signing and inserting are now one transaction that takes the write lock
  first, and `busy_timeout` now applies to every pooled connection.
- The legacy `source` column rebuild ran on every open, so a writer that landed in
  between saw a table with no `source` column. It now runs only on a store that still
  has the old constraint, inside one transaction.
- Concurrent MCP requests indexing new notes failed with `SQLITE_BUSY`.
- A commit message could forge a `reverted` outcome on a file with a non-ASCII name.

### Security

- **A link is never written through.** Every write into `.githints/` refused to
  follow a symlink or junction in its directory but not at the target, so a link
  such as `CHANGES.md -> store.db` (which a clone can ship in shared mode) destroyed
  the change log on the next record. The target and every parent are now checked.
  The same applied to hints, `graph.html` and `notes.html`.
- Notes are read as plain files only: symlinks, hard links (so a second name for the
  legacy `.salt` is not served), junctions and unsafe or secret-shaped names are
  refused, and a note is re-checked against the index before it is shown or exported.
- Exports are built from queries and never copy `.githints/`; they refuse non-empty
  or linked destinations, including a Windows junction that points into `.githints`,
  and CSV cells that would run as a spreadsheet formula are neutralized.
