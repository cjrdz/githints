# githints usage guide

How to install githints, connect it to your editors and agents, and use it day
to day.

After [installing](#install), three commands are all most people need:

```sh
githints setup     # once per repository: hooks, store, and MCP registration for your editors
githints doctor    # whenever something seems off: checks everything, prints a fix per problem
githints brief     # before you start: failed attempts, uncommitted work, what changed lately
```

Your agent does the rest through the MCP tools; see [Daily workflow](#daily-workflow).

- [Install](#install)
- [Set up a repository](#set-up-a-repository)
- [Connect your editors and agents](#connect-your-editors-and-agents)
- [What to commit and what to keep local](#what-to-commit-and-what-to-keep-local)
- [Daily workflow](#daily-workflow)
- [Integrity: verify, anchors and the salt](#integrity-verify-anchors-and-the-salt)
- [Structural index](index.md#structural-index)
- [Dependency graph](index.md#dependency-graph)
- [Configuration](#configuration)
- [Sharing history with your team](#sharing-history-with-your-team)
- [Single repos, monorepos and multiple repos](#single-repos-monorepos-and-multiple-repos)
- [Upgrading](#upgrading)
- [CLI reference](#cli-reference)
- [Troubleshooting](#troubleshooting)
- [Uninstall](#uninstall)

## Install

Supported platforms: Linux, macOS and Windows, on amd64 and arm64.

`git` must be installed and on `PATH` — githints shells out to it for
everything that matters. On Windows install
[Git for Windows](https://gitforwindows.org/), which also provides the POSIX sh
that runs the git hooks.

### Install script (recommended)

No Go toolchain needed. Both scripts download a prebuilt binary and verify it
against the release `checksums.txt` before installing. If the checksum cannot be
checked at all (no `checksums.txt`, or no SHA-256 tool), they stop rather than
install an unverified binary. When the GitHub CLI is installed and signed in,
they also run `gh attestation verify` to confirm the archive was built by this
repository's release workflow. When [minisign](https://jedisct1.github.io/minisign/)
is installed, they check `checksums.txt.minisig`, the maintainer's signature
over `checksums.txt` (from v0.7.0 on), and stop if it does not verify.

```sh
# Linux / macOS
curl -fsSL https://raw.githubusercontent.com/cjrdz/githints/main/install.sh | sh
```

```powershell
# Windows
irm https://raw.githubusercontent.com/cjrdz/githints/main/install.ps1 | iex
```

| Variable | Effect |
| --- | --- |
| `GITHINTS_VERSION` | Install a specific tag instead of the latest release |
| `GITHINTS_BIN_DIR` | Install somewhere other than the default |
| `GITHINTS_INSECURE_SKIP_VERIFY=1` | Install even when the checksum cannot be checked (a mismatch is still fatal) |

The default is `/usr/local/bin` when writable, otherwise `~/.local/bin`; on
Windows, `%LOCALAPPDATA%\Programs\githints`, which is added to your user PATH.

A binary installed this way updates itself: `githints update`, then
`githints upgrade` in each tracked repository (see [Upgrading](#upgrading)).

### Native packages

Every release attaches `.deb`, `.rpm`, `.apk` and Arch `.pkg.tar.zst` packages
for amd64 and arm64. They install the binary at `/usr/bin/githints` and depend
on `git`. Download them from the
[releases page](https://github.com/cjrdz/githints/releases):

```sh
sudo pacman -U githints_<version>_linux_amd64.pkg.tar.zst   # Arch
sudo dpkg -i githints_<version>_linux_amd64.deb              # Debian, Ubuntu
sudo rpm -i githints_<version>_linux_amd64.rpm               # Fedora, RHEL
sudo apk add --allow-untrusted githints_<version>_linux_amd64.apk   # Alpine
```

Update a packaged binary the same way; `githints update` refuses to replace a
file the package manager owns and says so.

### From source

Requires the Go version in `go.mod` (currently 1.26.12) or newer:

```sh
go install github.com/cjrdz/githints@latest   # into $(go env GOPATH)/bin
go build -o githints .                        # from a checkout
```

Run the same `go install` to update; `githints update` leaves `GOPATH/bin` to
it. A build from a checkout reports its version as `dev`, which `update`
replaces only with `-force`.

### Where the binary lives, and why it matters

`githints init` records the binary's resolved path in each repository's git
hooks, so the hooks work even when a GUI git client runs them with a minimal
`PATH`. If that path disappears (a package-manager upgrade replacing a versioned
directory, or you moving the binary), the hooks fall back to `githints` on
`PATH`. Installing to a stable location, as the scripts and packages do, avoids
relying on the fallback. After moving the binary yourself, run
`githints upgrade` in each tracked repository; `githints doctor` warns when a
hook runs a different binary from the one you are running.

## Set up a repository

From the repository root:

```sh
githints setup
```

That is `init` plus registering the MCP server with your clients (next
section). `init` on its own:

- creates `.githints/` (private to your user: mode `0700`) with the store and
  an initial `CHANGES.md`;
- installs the `post-commit` and `pre-commit` hooks wherever git runs hooks for
  this repository, honoring `core.hooksPath` and linked worktrees;
- creates the integrity salt outside the repository;
- adds managed blocks to `.gitignore`, `AGENTS.md` and `CLAUDE.md`.

If a hook already exists, `init` stops and asks: `-chain` keeps yours and runs it
first, `-force` replaces it. If `core.hooksPath` points inside the repository
(husky, lefthook), `init` refuses to write machine-specific hooks into a
committed directory and prints the two lines to add there instead.

Every other command refuses to run until `init` has. Run `githints doctor`
afterwards to check the whole setup.

### Agent instruction files

Registering the MCP server makes the tools *available*; the instruction file is
what tells an agent to use them. `init` writes a managed block, bracketed by
`<!-- >>> githints (managed) -->` and `<!-- <<< githints (managed) -->`, into:

| File | Content | Read by |
| --- | --- | --- |
| `AGENTS.md` | the workflow rules | opencode, Codex, Gemini CLI, Cursor, Pi and most other agents |
| `CLAUDE.md` | `@AGENTS.md` | Claude Code, which reads `CLAUDE.md` and follows the import |

So every client sees the same rules from one place. The block is written as the
loop an agent works in: start with `get_session_context`, check a file's history
before editing it, record each change right after the edit (one record per file
per logical change, with a reason that gives the evidence or constraint), record
how it turned out after testing, and review before committing. It also says what
not to record: formatting-only edits, generated files and lockfiles.

Content outside the markers is never touched. Re-running `init`, or
`githints upgrade` after updating githints, rewrites the blocks in place;
`doctor` warns when a block differs from what the running version writes. A
file whose block you deleted is left without one by `upgrade`. The MCP server
sends the same rules, condensed, in its `instructions` field, for clients that
read no file.

## Connect your editors and agents

`githints serve` is a stdio MCP server. `githints setup` registers it with every
client it detects, from the client's command on `PATH` or its folder in the
repository:

```sh
githints setup                         # detected clients
githints setup -clients=claude,vscode  # exactly these
githints setup -clients=all            # every project-level client
githints setup -dry-run                # show what would be written, write nothing
githints setup -list                   # supported clients, and which are detected
githints setup -update                 # refresh githints' own entries, e.g. after putting githints on PATH
githints setup -print -clients=<client> # print one client's entry, write nothing
githints setup -skill -clients=claude,codex # also install the githints agent skill
```

| Client | File written | Notes |
| --- | --- | --- |
| Claude Code (`claude`) | `.mcp.json` | Warp reads it too |
| Pi (`pi`) | `.mcp.json` | read through the pi-mcp-adapter extension; shares the file with Claude Code |
| opencode | `opencode.json` | an `opencode.jsonc` with comments is left to you |
| Codex CLI | `.codex/config.toml` | read only for projects you marked trusted; pins the root |
| VS Code / Copilot (`vscode`) | `.vscode/mcp.json` | `servers` with `type: stdio` |
| Cursor | `.cursor/mcp.json` | root via `${workspaceFolder}` |
| Zed | `.zed/settings.json` | `context_servers` |
| Kiro | `.kiro/settings/mcp.json` | pins the root |
| Gemini CLI | `.gemini/settings.json` | |
| JetBrains Junie | `.junie/mcp/mcp.json` | pins the root |
| Continue | `.continue/mcpServers/githints.json` | pins the root |
| Amazon Q CLI (legacy) | `.amazonq/mcp.json` | pins the root |
| Claude Desktop | user config | global: only when named |
| Windsurf / Devin Desktop | `mcp_config.json` | global: only when named |
| Cline CLI | `~/.cline/data/settings/cline_mcp_settings.json` | global: only when named |
| Goose, JetBrains AI Assistant | — | prints the steps to follow |

What `setup` will and will not do:

- It only ever adds githints' own entry. Other servers and settings are kept,
  and an existing githints entry is left alone unless you pass `-update`.
- A file with comments (JSONC) is never rewritten; you get the entry to paste.
  Codex's TOML is only appended to.
- "Pins the root" means the entry carries this checkout's absolute path,
  because that client does not document starting servers in the project
  directory.
- Global configs are shared by every project on the machine, so each repository
  gets its own entry (`githints-<repo>-<hash>`), and the file is backed up to
  `<file>.githints-backup` before the first change.
- If `githints` is not on `PATH`, entries use the binary's absolute path and
  `setup` says so. Global entries always do, since GUI apps often start with a
  minimal `PATH`.

Restart or reload the client afterwards so it starts the server.

What a client gets from the server, whichever one it is:

- **Tool annotations.** Nine tools are marked read-only; `record_change`,
  `record_outcome` and `record_review` only append; `record_note` is marked
  destructive because `replace=true` overwrites a note. None reaches the
  network. Clients use these to decide which calls need your confirmation.
- **Its own name on what it records.** A write that passes no `agent_id` is
  recorded as `client:<name>/<version>` from the client's `initialize` request
  (`client:claude-code/2.1.0`, `client:opencode/1.0.0`), so `githints log`
  shows which client made each change.
- **A reminder about unrecorded edits.** A tool result can carry one extra line
  naming files changed this session without a record; see
  [Configuration](#configuration) to turn it off.

### The agent skill

githints also ships its guidance as an [Agent Skill](https://agentskills.io):
`skills/githints/SKILL.md`, which a client loads when its description matches
the task (a repository with `.githints/`, the start of a session, an edit, a
commit). It names the same tools as `AGENTS.md` and the server's instructions,
and a test keeps all three in step. Installing it is your choice:

```sh
githints setup -skill -clients=claude,codex
```

It is written once into each skills directory the named clients read:

| Directory | Read by |
| --- | --- |
| `.claude/skills/githints/` | Claude Code, Continue (and opencode, Cursor, Copilot, Cline) |
| `.agents/skills/githints/` | Codex, Pi, opencode, Gemini CLI, Cursor, Zed (and Kiro CLI, Junie CLI, Copilot, Goose, Windsurf) |
| `.github/skills/githints/` | VS Code / Copilot |
| `.kiro/skills/githints/` | Kiro |
| `.junie/skills/githints/` | JetBrains Junie |

Amazon Q reads no skills; it still has `AGENTS.md` and the server's
instructions. A client that reads two of these directories may list the skill
twice; that is harmless. A `SKILL.md` that githints did not write is left
alone. The skill is plain text you can commit, so the whole team gets it.
`githints upgrade` refreshes a copy an older githints wrote, and `doctor` warns
when one differs from what the running version carries.

### The Claude Code plugin

The repository is also a Claude Code plugin marketplace. Its one plugin
bundles the skill above and the MCP server entry (`githints serve`), so a
Claude Code user gets both without `setup` writing client configs:

```sh
claude plugin marketplace add cjrdz/githints
claude plugin install githints@githints --scope project
```

The plugin does not install githints itself: the `githints` binary must be on
`PATH` (see [Install](#install)), and each repository still needs
`githints init`, which installs the hooks and creates `.githints/`. In a
repository without it, the server stops at start with a message saying so.
That is why `--scope project` is the better choice: the plugin is enabled in
`.claude/settings.json` for the repositories that use githints, rather than
for every project you open. Codex reads the same marketplace file.

Use the plugin or `githints setup -clients=claude`, not both: each registers
the server, and Claude Code would start it twice. `githints doctor` counts a
plugin enabled in `.claude/settings.json` (or `settings.local.json`) as a
registration and warns when `.mcp.json` registers githints as well.

### Writing an entry by hand

Every client needs the same two things: a command that runs `githints serve`,
and a repository root. `githints setup -print -clients=<client>` prints the exact entry. For
example, Claude Code's `.mcp.json`:

```json
{
  "mcpServers": {
    "githints": { "type": "stdio", "command": "githints", "args": ["serve"] }
  }
}
```

A client that starts servers somewhere other than the repository needs the root
pinned:

```sh
githints serve -root=/path/to/repo             # flag
GITHINTS_ROOT=/path/to/repo githints serve     # environment
```

Precedence is the flag, then `GITHINTS_ROOT`, then `CLAUDE_PROJECT_DIR` (which
Claude Code sets for the servers it starts), then the working directory.
Nothing but JSON-RPC is ever written to stdout, so no client needs special
handling.

## What to commit and what to keep local

| Path | Commit it? |
| --- | --- |
| `.githints/` | **No**, in the default private mode: `init` gitignores it. It holds the store, the index and your rendered notes. In shared mode (`init -share`) the rendered markdown is meant to be committed and the state files stay ignored; see [Sharing history](#sharing-history-with-your-team). |
| The integrity salt | **Never.** It is the key to the change log and lives outside the repository (`githints salt path`). Back it up with `githints salt export`. |
| `AGENTS.md`, `CLAUDE.md` (managed blocks) | **Yes.** They tell every agent on the team to use githints. |
| `.gitignore` (managed block) | **Yes.** |
| Project MCP configs (`.mcp.json`, `.vscode/mcp.json`, ...) | **Only if portable**: when they name `githints` (on `PATH`) and do not pin an absolute root. Entries that pin the root, or point at an absolute binary path, are specific to your machine. `githints setup` tells you which ones those are. |
| `*.githints-backup` | **No.** Backups of global client configs, kept next to them. |
| `.githints/graph.html` | **No** (it is inside `.githints/`). Export elsewhere with `-o` if you want to publish a graph. |
| `.githints/notes/`, `.githints/notes.html` | **No**, in either mode. Notes are private by decision: they can hold whatever an agent was told. Back them up yourself if they matter. |
| `refs/notes/githints` | **Push it** (`githints anchors push`) if you want the Merkle anchors to exist anywhere but your machine. Git does not push notes by default. |

## Daily workflow

1. Edit a file.
2. Record it: the agent calls `record_change` (with `changes=[...]` for several
   files) with a concrete summary and a reason, one record per file per logical
   change. By hand: `githints record -file=F -summary="..." -reason="..."`.
   Both record what they are given, and both add hints when it is thin: no
   reason, a generic summary ("Updated function", or the file name), or the
   same summary as the file's previous change.
3. Commit as usual. The post-commit hook ties the pending records to the commit
   and writes a fallback entry for any changed file nobody described, so nothing
   is silently lost.

Later, when you know how it turned out, record that too:
`record_outcome(change_id, outcome, note)` or
`githints outcome -id=N -state=failed -note="..."`. See
[Outcomes](#outcomes).

Reading it back, from MCP or the CLI:

| Question | MCP tool | CLI |
| --- | --- | --- |
| Where do I start? | `get_session_context()` | `githints brief` |
| Why is this file like this? | `query_changes(file)` | `githints log -file=F` |
| Why is this line here? | `query_changes(file, line)` | `githints log -file=F -line=N` |
| What happened recently? | `query_changes()` | `githints log` |
| Where did we change X? | `query_changes(query)` | `githints log -query=Q` |
| What changed between two dates? | `query_changes(since, until)` | `githints log -since=T -until=T` |
| What does the diff really say? | `get_diff(file, hash?)` | `githints diff -file=F [-hash=H]` |

Diffs are redacted: hunks of credential-carrying files (`.env*`, `*.pem`,
`*.key`, `id_rsa*`, `*secret*`, ...) and lines matching a known secret shape come
back as `[REDACTED SECRET LINE]`. They are truncated at about 128 KiB with an
explicit marker. `query` takes plain words: every word must appear in the
summary or reason, as a prefix, and punctuation separates words, so
`auth-token` finds "rotate the auth token". For an FTS5 `MATCH` expression
(`OR`, `NEAR`, column filters) pass `raw=true`, or `-raw` on the command line.
The filters combine: `githints log -file=F -query=Q -since=2026-01-01`
searches one file's history after a date.

The names replaced in 0.3.0 were removed in 0.4.0: `get_file_history`,
`get_recent_changes`, `search_changes` and `get_changes_in_range` are
`query_changes`; `record_batch` is `record_change` with `changes=[...]`;
`list_symbols` is `find_symbol(file)`; `get_index_summary` is
`get_dependents()` with no file. On the command line, `history`, `recent`,
`search` and `changes` are `log`, `status` is `doctor`, `rotate-salt` is `salt
rotate`, `remove` is `uninstall -keep-data`, and `mcp-config` is `setup -print
-clients=NAME`; running an old name prints its replacement.

### Exporting

`githints export -o DIR` writes the log as plain files for people and notebooks:

| File | What it is |
| --- | --- |
| `changes.jsonl` | Every row, one JSON object per line, exact. Includes outcome rows (`kind: "outcome"`) and each row's `hmac`. |
| `changes.csv` | The same columns. Any cell that would run as a spreadsheet formula (it starts with `=`, `+`, `-` or `@`, after any leading whitespace) gets a leading `'`, so a summary cannot execute in Excel or Sheets; use the JSONL when you need the text exactly. |
| `CHANGES-full.md` | Every change, newest first, grouped by commit, with its reason and its newest outcome. `CHANGES.md` stops at 100 rows. |
| `hints/<file>.md` | The per-file history for every file, regenerated from the store. |
| `notes/` | The notes githints accepted, in canonical form (`-no-notes` leaves them out). |
| `manifest.json` | Counts, the sha256 and size of every other file, the whole-log Merkle root, and what `githints verify` said at export time (chain, clock tamper, anchors). Written last: a directory without one did not finish. |
| `githints.duckdb.sql` | With `-duckdb`: a script that loads the pack into DuckDB. |

```sh
githints export -o ~/exports/myrepo-2026-10 -duckdb
cd ~/exports/myrepo-2026-10 && duckdb githints.duckdb < githints.duckdb.sql
```

The script defines `log` (every row, typed), `changes`, `outcomes`,
`failed_attempts` (changes whose newest outcome is failed, partial or reverted),
`changes_per_file` and, when notes were exported, `notes`. It reads the files
beside it by fixed names and contains none of the log's text, so there is nothing
in it for a summary to inject into. DuckDB is a place to explore the pack, not
something githints runs or depends on.

What it will not do:

- **Overwrite.** `DIR` must not exist or must be an empty directory, and nothing
  is ever written over an existing file. Export into a new directory each time.
  `DIR` cannot be inside `.githints/`.
- **Copy state.** The pack is built from queries on the store and the notes, never
  by copying `.githints/`, which also holds the integrity salt, the repository id
  and the databases. It contains no salt or key, and no path of the machine that
  made it: when the salt is missing the manifest says the chain is `unavailable`
  in fixed words, not with the path.
- **Make notes safe to render.** `notes/` holds each note's markdown exactly as
  written, so a previewer would fetch a hostile note's images and run its embedded
  content. Open the pack's notes as text unless you trust their authors; the
  manifest says so too.
- **Prove anything.** A pack is not signed. Whoever holds a copy can change it, and
  the manifest's hashes only detect accidents. `githints verify` in the repository
  is the check, and `log.root` in the manifest is the value to compare with the
  newest `githints-log-root` in `refs/notes/githints`.

A pack written when `githints verify` would have failed is still written, with
`verify` saying so and a warning on stderr: a log worth investigating is worth
exporting.

### Notes

A change log says what changed. A note holds what it cannot: why an approach was
chosen, the plan for a refactor, a bug that took an afternoon to understand.
Notes are markdown files in `.githints/notes/`, so they are yours to read and
write by hand, and an agent can leave one so the next session does not
rediscover it.

```sh
githints note record -title="Why token rotation moved" -body=- -tags=auth \
    -files=internal/auth/token.go < why.md
githints note search -query=rotation          # words, as prefixes, all required
githints note search -file=internal/auth/token.go
githints note list | get NAME | delete NAME | render
```

The MCP tools are `record_note` and `search_notes` (`name` reads one in full).
`get_session_context` and `githints brief` list the newest.

A note is a file named with lowercase letters, digits and hyphens, then `.md`,
with optional front matter:

```markdown
---
title: Auth Refactor Plan
tags: [auth, refactor]
related_files: [internal/auth/token.go]
related_changes: [142, 143]
---

Move token rotation out of the handler. See [[token-notes]] and
[[internal/auth/token.go]].
```

The front matter is a small subset of YAML read by hand: flat `key: value` lines,
lists on one line (`[a, b]`), nothing else. Other keys are ignored. A file with
none takes its title from its first `# ` heading or its name. `[[name]]` links a
note and `[[path/to/file.go]]` a file; searching by `-file` finds notes that
name a file either way. Links are not followed anywhere: they relate notes to
each other and to files in the index.

What githints does about notes being untrusted text:

- **Not integrity-checked.** Nothing signs a note. Whoever can write
  `.githints/notes/` can write a note, and everything that shows one says so.
- **Never instructions.** A note reaches the model like a summary does: flattened,
  stripped of terminal escapes, labelled as data.
- **Credentials are refused.** After control and zero-width characters are
  stripped, a note that matches a known secret pattern is rejected when recorded
  and left out of the index if a hand edit adds one, which also stops its old
  text being served.
- **Opened as text, not rendered.** A note is markdown, and a markdown previewer
  (or an editor with plugins that run templates) can fetch images and run
  embedded content. githints never renders note text as markup, but the files are
  yours to open: do that with notes you trust, and treat a note that arrived from
  a clone like any file from one.
- **Plain files only.** Every read goes through `internal/safefs`, and a note
  that is a symlink, or a `notes/` that is one, is refused (a link inside
  `.githints/` would otherwise let `notes/x.md` read `store.db`). A note with more
  than one hard link is refused too: a second name for a state file such as the
  legacy `.salt` is an ordinary file as far as `Lstat` can tell, so the link count
  is read from the open file (on Windows, from the file handle). Git clones cannot
  carry hard links, so this guards the local directory.
- **The index is not believed.** The search index is a cache in a file anyone who
  can write it can edit. A note is checked again against every rule before it is
  shown in full or exported; a row that fails is dropped and the file read again.
- **Bounded.** Body 32 KiB, 20 tags, 50 related files and changes, 100 links, at
  most 500 notes; a hand-edited file over 128 KiB is skipped. `githints note list`
  says which files were left out and why.

`githints note render` writes `.githints/notes.html`: one offline page to browse,
search and filter notes by tag. It cannot reach the network (a
`default-src 'none'` policy pins its single script and style by hash) and it
shows note text as plain text, not rendered markdown, because rendering would
mean building markup from text another agent wrote. It is refreshed whenever a
note is recorded or deleted and when `note list` notices a hand edit.

Notes are searched through tables in `index.db`, which is rebuilt from the files
at any time and kept even when `index.enabled` is false (the file then holds only
notes). A structural-index reset does not touch them.

### The session brief

`githints brief` prints, and `get_session_context` ends with, one digest in place
of the usual round of lookups. Sections are ranked, and a lower one is dropped
before a higher one is cut:

1. **Attempts that failed, partly worked or were reverted** (outcomes), newest
   first. A change later marked `worked` is not listed.
2. **Uncommitted** records, newest first, with the total.
3. **Recent commits** and the files they touched.
4. **Blast radius**: which files import the packages changed most recently, from
   the structural index (with its age, since it can be stale). Test files are
   skipped; they are not imported. Absent when there is no index.
5. **Files that change together**: other files recorded in at least two of the
   same commits as a recently changed file.
6. **Notes**: the newest few, flagged as not integrity-checked.

The size is capped by a token budget (`-budget=N`, 200 to 8000, default 1500),
estimated as bytes / 4 and enforced in Go, so the digest never exceeds it:
sections are listed whole-line by whole-line, and one is shown only if its
heading and first item fit. Every stored string is flattened to one line,
stripped of terminal escapes and clipped, and the digest says it is data rather
than instructions. It reads the store without re-verifying the chain, so run
`githints verify` when integrity matters.

### Outcomes

A change says what was done; an outcome says how it went. `history`, `recent` and
the per-file hints list every change with a `#id` and, underneath, its newest
outcome:

```text
[2026-10-16T14:02:11Z] #41 internal/auth/token.go (agent, a1b2c3d4): Added a retry loop to Refresh
    outcome: failed — deadlocks when the token endpoint is slow; the lock is held across the retry
```

The states are `worked`, `partial`, `failed`, `reverted` and `unknown`. A note is
required for `partial`, `failed` and `reverted`: "failed" without a reason is the
mistake outcomes exist to stop someone repeating. An outcome is appended, never
edited, so recording a second one supersedes the first in the listing while both
stay in the log. It is signed into the same HMAC chain as every change, and
`githints verify` also checks that it points at an earlier change whose diff is
still the one it was recorded against.

**Reverts are noticed automatically.** When the post-commit hook sees a commit
whose message says `This reverts commit <hash>` (what `git revert` writes), it
marks the recorded changes of that commit `reverted`, with a note naming the
reverting commit and the label `(auto-detected)` so it is not mistaken for
something an agent asserted. A commit message is only a claim, so the hook checks
the tree before believing it: a change is marked only if the reverting commit
touched its file *and* the file now holds exactly what it held before the
reverted commit. A forged message, a conflicted revert, and the files a partial
revert left alone are not marked. The marker is stored under the reverting
commit, so that commit's Merkle anchor covers it, and running the hook twice
records it once.

A detected revert does not hide what an agent already said. If an agent recorded
why the change failed and the revert is detected afterwards, the brief,
`githints log`, `query_changes` and the export show the agent's note after the
revert:

```text
    outcome: reverted (auto-detected) — Reverted by commit 800b60c3.
    earlier: failed — A revoked token stayed valid for up to five minutes on the other replicas.
```

The per-file hints and `CHANGES.md` keep showing only the newest outcome.

A revert of a rename is detected: for this check the old and the new path both
count as touched, because git's default rename detection shows only the old one
while the change being undone was recorded under the new.

What it cannot see: `git reset` and force-pushes leave no revert commit, and
amend, rebase and cherry-pick are not followed. If a revert is itself reverted
the original change still reads `reverted`; record a `worked` outcome to correct
it.

Outcome rows are not changes: they do not appear in search, `CHANGES.md`, the
status counts, or the rows a commit claims.

Older githints binaries do not know the outcome fields. Opening a store that has
outcomes with one makes `verify` report those rows as not recomputing, and lists
them as ordinary changes. Upgrade every machine that shares a store.

### Limits

Writes and reads are bounded, and exceeding a limit is an error, never a silent
truncation: summary and reason 4000 bytes each, `agent_id` 128 bytes (when an
MCP client passes none, githints records `client:<name>/<version>` from the
client's own `initialize` request, shortened to fit), batches of
at most 100 (atomic: all rows land or none), search queries 500 bytes (in plain
words, at most 10 words of 64 bytes each), every `limit` between 1 and 500. A summary or reason carrying a recognizable credential
(cloud or API key, GitHub, GitLab, npm or Slack token, private key, JWT) is refused. Control
characters, terminal escapes, bidi overrides and zero-width characters are
removed before storing.

### Pre-commit gate

The `pre-commit` hook checks three things, in this order:

- **Lines that look like credentials.** Every line the commit adds is checked
  against the same credential shapes record_change refuses (cloud and API keys,
  GitHub, GitLab, npm and Slack tokens, private keys, JWTs), after removing the invisible
  characters that could split a key. The hook names the file and line, never
  the value. `.githintsignore` does not apply. `GITHINTS_SECRET_BLOCK=1` makes it
  stop the commit.
- **Staged files with no pending record.** `GITHINTS_PRECOMMIT_BLOCK=1` makes it
  stop the commit.
- **High-risk changes without an approved review**, when `review.gate` asks for
  it; see [Risk-scaled review](#risk-scaled-review).

```sh
export GITHINTS_SECRET_BLOCK=1      # stop a commit that adds a credential
export GITHINTS_PRECOMMIT_BLOCK=1   # stop a commit with unrecorded files
```

Only those, and the review gate, block. If githints itself fails (a
locked store, a bad config), the hook prints the problem and lets the commit
through.

### Risk-scaled review

Some changes deserve a careful review and most do not. githints says which,
and keeps a signed receipt of the review; it never runs the review itself,
calls a model, or commits. The idea comes from receipt-driven development: a
finished change is frozen, its risk decides how deep the review goes, and an
approval is a one-time receipt.

1. Stage the change, then ask how deep the review should go:
   `review_status()` or `githints review`. The level comes from *what* changed,
   not how much:

   | Level | Review | Comes from |
   | --- | --- | --- |
   | low | none | documentation and tests only |
   | medium | one lens | ordinary code; routes, models, jobs and other facets |
   | high | four lenses: risk, resilience, readability, reliability | security code (auth, crypto, sessions, tokens, permissions...), CI, infrastructure (Dockerfiles, Terraform, Kubernetes...), migrations, git hooks, dependency manifests and lockfiles; a file imported by 15 or more others; any of these in the change |

   A recent failed or reverted change to a file raises it one level. Files that
   usually change with the staged ones but are not staged are listed to read
   first.
2. Review it by those lenses, then record the result for exactly what is
   staged: `record_review(verdict, findings, lenses)` or
   `githints review record -verdict=approved -lenses=risk,resilience,readability,reliability -findings="..."`.
   The verdict is `approved`, `escalated` (a person must decide) or
   `inconclusive`; findings are required unless approved.
3. Commit. The commit of that exact tree on that base uses the receipt up, and
   the commit's Merkle anchor covers it. Staging anything else leaves it
   behind, and a used receipt never applies again.

The receipt is signed into the change log like everything else, and `verify`
checks that each used receipt's commit really has the tree it reviewed.

To enforce it, set `review.gate` in `.githints/config.json`: `"warn"` prints a
warning, `"block"` stops the commit of a high-risk change with no approval that
covers its level. `GITHINTS_REVIEW=0` turns review off for you whatever the
repository says.

`review.rules` marks more paths as a class (`docs`, `test`, `code`,
`security`, `ci`, `infra`, `migration`, `hooks`, `governance`). A rule can only
add to what a path already is, never lower its level, because `config.json`
arrives in clones:

```json
{
  "review": {
    "gate": "block",
    "rules": [{"match": "billing/**", "class": "security"}]
  }
}
```

`match` is `dir/**` (that directory anywhere), a path glob, or a file-name
glob. `githints review -json` prints the assessment and receipt state for
scripts and CI.

## Integrity: verify, anchors and the salt

```sh
githints verify
```

checks three things and exits 3 if any fails:

- **The HMAC chain.** Every row is signed with a key derived from the salt and
  your git `user.email`, and linked to the previous row. Outcome rows are checked
  too: each must point at an earlier change whose diff is still the one it was
  recorded against.
- **The rendered markdown** matches the store.
- **The Merkle anchors.** After each commit the hook writes a note to
  `refs/notes/githints` with a Merkle root of that commit's rows and of the whole
  log so far. Edited, deleted or re-pointed rows fail here even if someone
  re-signed the whole chain with the salt.

The chain alone cannot stop someone running as you, who can read the salt; the
anchors are the check for that case, and they are only as external as wherever
you push them: `githints anchors push [REMOTE]` sends them (git does not push
notes by default), `githints anchors fetch` brings a remote's back, and neither
ever forces. `githints doctor` warns while the newest anchors are only local.
See [SECURITY.md](../SECURITY.md#threat-model).

When git refuses a push or fetch of the anchors, githints fetches the
remote's into `refs/notes/githints-remote` and says which case you are in:

- **The remote has anchors this clone lacks:** `githints anchors fetch`, then
  push again.
- **Both sides have anchors the other lacks, on commits this repository has:**
  combine them with `git notes --ref=githints merge refs/notes/githints-remote`,
  then push.
- **The remote's anchors name only commits this repository does not have**
  (history that was rewritten, or another log): merging them
  would make `verify` report their rows missing. githints prints the commands
  to copy them to an archive ref on the remote and replace them with
  `--force-with-lease`, so the push fails if the remote changed meanwhile. It
  does not run them: replacing a remote's anchors is what the anchors exist to
  make visible, so that is your decision.

The salt lives outside the repository, keyed by an id in `.githints/repo-id`, so
moving or renaming the checkout keeps it:

```sh
githints salt path                   # where it is
githints salt export -o salt.txt     # back it up; keep it as private as a password
githints salt import salt.txt        # restore it, e.g. on a new machine
githints salt rotate [-force]        # new salt, every row re-signed
```

`salt rotate -force` re-signs rows even when the chain does not verify, which
also discards the tamper evidence; use it only when the old salt is gone for
good.

### Checking anchors in CI

CI cannot run `githints verify`: it needs `store.db` and the salt, and neither
leaves your machine (a tracked `store.db` is refused). What CI can check is the
part that is public once pushed: that every commit in a pull request carries an
anchor note, so it was made with githints' hooks running and its anchors were
pushed (`githints anchors push`). This needs only git, not githints or the salt:

```yaml
# .github/workflows/githints-anchors.yml
name: githints anchors
on: pull_request
permissions:
  contents: read
jobs:
  anchors:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
        with:
          fetch-depth: 0
      - name: Every commit in the pull request has a githints anchor
        shell: bash
        env:
          BASE: ${{ github.base_ref }}
          HEAD_SHA: ${{ github.event.pull_request.head.sha }}
        run: |
          if ! git fetch --no-tags origin "+refs/notes/githints:refs/notes/githints"; then
            echo "::error::no githints anchors on origin; run githints anchors push"
            exit 1
          fi
          missing=0
          for c in $(git rev-list --no-merges "origin/$BASE..$HEAD_SHA"); do
            # Bots (Dependabot) commit on GitHub's side, without the hooks.
            case "$(git log -1 --format=%ae "$c")" in *"[bot]@users.noreply.github.com") continue ;; esac
            if ! git notes --ref=githints show "$c" >/dev/null 2>&1; then
              echo "::error::$(git log -1 --format='%h %s' "$c"): no githints anchor"
              missing=1
            fi
          done
          exit "$missing"
```

The branch name and SHA reach the script through `env`, not `${{ }}` inside
`run`, so a crafted branch name cannot become shell code. Limits: a pull request
from a fork cannot push notes to your repository, so this suits branches in the
same repository; an anchor proves the hook ran on that commit, not that an
agent recorded why (a commit nobody recorded gets a fallback row and still an
anchor); and a squash or rebase merge makes new commits on the base branch that
have no anchors, so run it on pull requests rather than on pushes. The check
that catches an edited log is still `githints anchors fetch && githints verify`
on a machine that has the store, for example before tagging a release.

### Requiring that agents described the work

An anchor proves the hooks ran, not that an agent said why. On a machine that
has the store, `verify` can also check that:

```sh
githints verify -require-recorded=origin/main..HEAD
```

It fails (exit 3) when a commit in the range has no file an agent or `llm`
row describes: one only the post-commit hook noticed, or one made with the
hooks off. A commit counts as described when any one of its files is, so the
lockfiles and generated files an agent leaves unrecorded do not fail it. It
skips merge commits, commits by GitHub bots (`...[bot]@users.noreply.github.com`,
like Dependabot's), and commits that change nothing outside `.githints/`.
Without the flag `verify` checks what it always did.

An amend, rebase or cherry-pick gives a commit a new hash, and the agent's rows
stay with the old one. A commit is still counted as described when an earlier
commit an agent described, touching the same files, has the same
`git patch-id`: an amend that only rewords the message, or a rebase without
conflicts, keeps it. A squash does not, and neither does a rewrite after
`git gc` pruned the original, so run it on your branch before it is squashed:
in a `pre-push` hook, say, or before opening a pull request. It reads
`commit_hash`, which is outside the HMAC, so it checks how the work was
recorded, not whether the log was edited; that is still `verify` itself.
Ranges are capped at 1000 commits.

### History rewrites

`commit --amend`, `rebase` (interactive or not), `cherry-pick` and a later
`git gc` leave `githints verify` passing: a row's commit hash is outside the
HMAC, and each anchor names the commit it was written for, which a rewrite
does not change. What a rewrite does change:

- A row keeps the hash of the commit it was stamped with. After an amend or a
  rebase that commit is no longer in your history, and once `git gc` removes
  it, `githints diff -hash=` on it fails with "bad revision". The summary and
  reason are unaffected.
- git replays rebased and cherry-picked commits through the post-commit hook.
  Their records were used up by the original commits, so each replayed commit
  gets a fallback row ("Change detected by git hook"). `githints log -file=F`
  then shows the recorded rows on the old hashes and the fallback rows on the
  new ones; the recorded rows are the ones that say why.
- An amend gives the amended commit any rows recorded since the original
  commit; rows the original commit took keep its hash.

Re-pointing rows to the rewritten commits would need a post-rewrite hook that
also re-anchors them, which the anchors are designed to make visible; see the
[roadmap](roadmap.md#history-rewrites).

## Structural index

githints keeps a structural index of the code (symbols, imports, framework
facets) and a dependency graph over it. Both are documented in
[index.md](index.md): [how the index is built](index.md#structural-index),
[languages](index.md#languages), [import resolution](index.md#how-imports-are-resolved),
[framework facets](index.md#framework-facets) and the
[dependency graph](index.md#dependency-graph).

## Configuration

Per-repository settings live in `.githints/config.json`. Every key is optional:

```json
{
  "index": {
    "enabled": true,
    "languages": ["auto"],
    "max_bytes": 209715200,
    "max_file_size": 1048576,
    "parse_timeout_ms": 5000,
    "graph_html": false
  },
  "mcp": {
    "unrecorded_reminder": true
  }
}
```

| Key | Meaning |
| --- | --- |
| `index.enabled` | Build the index (and refresh it after each commit). |
| `index.languages` | Languages to index, or `["auto"]` (the default) for every supported one; see [Languages](index.md#languages). |
| `index.max_bytes` | Size cap for `index.db` (at most 1 GiB). A full rebuild refuses past it; the hook stops at the file that would cross it and says so. |
| `index.max_file_size` | Files larger than this are skipped (at most 64 MiB). |
| `index.parse_timeout_ms` | Per-file parse budget (at most 60 s). |
| `index.graph_html` | Keep `.githints/graph.html` current after `githints index` and every commit. |
| `mcp.unrecorded_reminder` | Remind the agent about files it changed without recording them (see below). On by default. |

Environment variables override the file: `GITHINTS_INDEX_ENABLED`,
`GITHINTS_INDEX_LANGUAGES` (a comma-separated list that replaces the configured
set), `GITHINTS_INDEX_MAX_BYTES`, `GITHINTS_INDEX_MAX_FILE_SIZE`,
`GITHINTS_INDEX_PARSE_TIMEOUT_MS`, `GITHINTS_INDEX_GRAPH_HTML` and
`GITHINTS_MCP_UNRECORDED_REMINDER`.

**Unrecorded-edit reminder.** After a successful MCP tool call other than the
`record_*` tools and `get_session_context`, the server checks `git status` (at most every two seconds)
for files changed since the server started that have no recorded change since
then, and adds one line to the result as its own text block:

    [githints] 2 files changed this session without a record: a.go, b.go. Call record_change.

Files already changed when the session started are left out until they are
edited again (their size or modification time changes); ignored files and
`.githints/` are always left out; at most five names are shown; the same set is reported once. A
record made with `githints record` counts too. The line is part of the tool
result, never written anywhere else.

Other variables: `GITHINTS_ROOT` (pin the served repository),
`GITHINTS_PRECOMMIT_BLOCK=1` and `GITHINTS_SECRET_BLOCK=1` (make the
pre-commit checks block), `GITHINTS_REVIEW=0` (turn review off), `GITHINTS_SALT_DIR` (where
salts live).

`config.json` is repository content, so it can arrive in a clone. Its limits are
bounded for that reason. An `ollama` block left by an earlier release is
ignored.

## Sharing history with your team

By default `.githints/` is gitignored and everything stays on your machine. To
let the rendered markdown travel with the repository, initialize in shared mode:

```sh
githints init -share
```

Then only the state files are ignored, and `CHANGES.md` and the per-file hints
can be committed:

```gitignore
# >>> githints (managed)
.githints/store.db*
.githints/index.db*
.githints/.salt
.githints/.salt.new
.githints/repo-id
.githints/config.json
.githints/notes/
.githints/notes.html
# <<< githints (managed)
```

The hook renders markdown *after* a commit, so updated hints land in the next
commit. If `CHANGES.md` or a hint conflicts in a merge, run `githints render` to
regenerate every file from the store.

## Single repos, monorepos and multiple repos

- **Single repository**: the default; run `githints setup` once.
- **Monorepo**: run `githints setup` once at the root. History, search and
  verify cover the whole tree, and the index resolves imports per package (see
  [How imports are resolved](index.md#how-imports-are-resolved)). Use
  `githints index graph -focus=...` to look at one package. Two Python projects
  that both have a top-level package named `app` still share that name, so
  imports between such projects can attach to the wrong one.
- **Multiple repositories**: run `githints setup` in each. Stores, salts, hooks
  and MCP servers are separate, and there is no cross-repository view. Do not
  share a `store.db` between repositories.

## Upgrading

```sh
githints update          # replace this binary with the latest release
githints upgrade         # in each tracked repository
```

**Coming from 0.4.0 or older?** `githints update` arrived in 0.5.0, so an older
binary does not have it. Reinstall once the way you installed githints (the
install script, your package manager, or `go install`), then run
`githints upgrade` in each tracked repository. From 0.5.0 on, `githints update`
does the install.

`githints update` is the only command that uses the network. It finds the
latest release the way `install.sh` does (the redirect from
`github.com/cjrdz/githints/releases/latest`), downloads the archive for this
OS and architecture, `checksums.txt` and its signature
`checksums.txt.minisig`, and refuses a release whose signature does not verify
with a key built into githints, then a checksum mismatch or a missing entry.
`checksums.txt` sits beside the archive, so on its own it only catches a broken
download; the signature is made with a key the maintainer keeps offline, so a
changed release asset or a compromised release workflow cannot produce one.
Releases before v0.7.0 are not signed and `update` does not install them: use
the install script with `GITHINTS_VERSION` to go back to one. It then checks
that the new binary runs and reports the expected
version, and only then replaces the running one by rename. On Windows the old
binary is kept as `githints.exe.old` until a later run removes it, or as
`githints.exe.old-1`, `-2`... while an MCP server still runs an earlier one.
It prints the
`gh attestation verify` command for checking build provenance; it does not run
it.

| Flag | Does |
| --- | --- |
| `-check` | Only compare the running and latest versions: exit 0 up to date, 10 update available, 1 error (offline included); for a packaged install it names the package manager's command |
| `-version TAG` | Install that release instead of the latest. Write it with a space: Windows PowerShell 5.1 splits an unquoted `-version=v0.5.0` at the first dot |
| `-force` | Reinstall the same release, replace a development build, or, with `-version`, downgrade |
| `-yes` | In a tracked repository, run `githints upgrade` afterwards without asking |

It refuses to replace a binary a package manager or `go install` owns
(`/usr/bin`, Homebrew, Nix, snap, Scoop, Chocolatey, winget, `GOPATH/bin`) and
names the command to use instead. A snapshot build (`X-next`) counts as newer
than `X`; a development build needs `-force`.

`githints upgrade [-dry-run]` works offline and changes nothing on a second
run. It repoints githints' hooks at the running binary, refreshes the managed
blocks in `AGENTS.md`, `CLAUDE.md` and `.gitignore` (a file without a block,
or a hook githints did not install, is left alone), rebuilds the index when it
was built by an older version or never fully, runs `doctor`, and asks you to
restart MCP servers when the binary managing the repository changed. `doctor`
points at it when a hook runs another binary, a managed block is out of date,
or the index needs a rebuild.

`-dry-run` and `doctor` read the index without changing it, so an index from
another githints is reported as needing a rebuild rather than reset. Like every
other command, they do bring `store.db` up to the running binary's schema when
they open it; those migrations only add, and the next record would make them
anyway.

If you install the new version another way (a package manager, the install
scripts), run `githints upgrade` in each tracked repository afterwards.

The post-commit hook only rescans changed files, so after an upgrade that
changes import resolution, the hook and `doctor` both say when a full
rebuild is needed. An index from before 0.2.4 has no stored import
keys; the first hook run computes them, so it takes as long as a hook did
before, and the runs after it are faster. MCP clients pick up the new binary when they next
start the server.

**Upgrade every copy of githints that touches a repository, together.** Old
change logs, hints and anchors verify unchanged with a new binary, and nothing
needs migrating. The reverse is not true once outcomes exist: a version that
predates them does not know the new fields, so it reports outcome rows as
`hmac does not recompute`, lists them as ordinary changes, and, if its
post-commit hook runs, claims them for a commit and writes an anchor that the new
version then reports as a problem for good. That happens when a long-running MCP
server, an editor extension, or a hook that names an old binary path is left
behind. Restart MCP servers after upgrading, and run `githints upgrade` so each
hook names the new binary; `githints doctor` warns when a hook runs another one. To go back
to an older version on a store that has outcomes, export first
(`githints export -o DIR`).

## CLI reference

Every command takes `-h`. Exit status: 0 ok, 1 error, 2 usage error, 3 `verify`
found problems, 10 (`update -check`) an update is available.

| Command | Does |
| --- | --- |
| `setup [-clients=a,b\|all] [-dry-run] [-list] [-update] [-share] [-chain]` | `init` if needed, then register the MCP server with clients |
| `setup -print -clients=CLIENT` | Print one client's MCP entry, write nothing |
| `init [-chain\|-force] [-share]` | Set up `.githints/`, the hooks, the salt and the managed blocks |
| `uninstall [-dry-run] [-force]` | Full removal: hooks, project MCP entries, managed blocks, anchors, `.githints/` and salt |
| `uninstall -keep-data [-dry-run]` | Stop tracking: remove the git hooks, keep `.githints/` and configs |
| `doctor` | Check everything githints depends on, count the log and how much of it agents described; prints a fix per problem; changes nothing |
| `update [-check] [-version TAG] [-force] [-yes]` | Replace this binary with a verified release; the only command that uses the network; see [Upgrading](#upgrading) |
| `upgrade [-dry-run]` | Repoint the hooks, refresh the managed blocks and rebuild a stale index for the running binary, then run `doctor` |
| `serve [-root=PATH]` | Run the MCP stdio server |
| `record -file=F -summary=S [-reason=R] [-agent-id=A]` | Record a change by hand |
| `export -o DIR [-duckdb] [-no-notes]` | Write the log, hints and notes as JSONL, CSV and markdown, with a manifest; see [Exporting](#exporting) |
| `note list\|search\|get\|record\|delete\|render` | Markdown notes under `.githints/notes/`; `githints note help` |
| `outcome -id=N -state=S [-note=T] [-agent-id=A]` | Record how change #N turned out (worked, partial, failed, reverted, unknown) |
| `log [-file=F] [-query=Q] [-since=T] [-until=T] [-limit=N]` | The change log, newest first: a file's history, a full-text search, a time range (RFC 3339, a date or Unix seconds), combined as given |
| `log -file=F -line=N` | Why line N is there: the commit that last changed it (renames followed), what was recorded for the file in it, and the review it used |
| `brief [-budget=N]` | Session-start digest: failed attempts, uncommitted work, recent commits, blast radius, co-changing files |
| `diff -file=F [-hash=H]` | Redacted diff of the working tree, or of one commit |
| `review [-json] [PATH...]` | How deep a review the staged change (or PATHs) needs and why, and whether a receipt covers it; see [Risk-scaled review](#risk-scaled-review) |
| `review record -verdict=V [-findings=F] [-lenses=a,b] [-agent-id=A]` | Sign a review receipt for exactly what is staged |
| `verify` | Check the HMAC chain, the rendered markdown and the Merkle anchors |
| `anchors push\|fetch [REMOTE]` | Push or fetch `refs/notes/githints` (default remote `origin`); never forced |
| `render` | Regenerate the change-log markdown from the store |
| `salt path\|export [-o FILE]\|import [-force] FILE` | Locate, back up or restore the salt |
| `salt rotate [-force]` | New salt, every row re-signed |
| `index [-force]` | Rebuild the structural index |
| `index status` / `verify` / `languages` | Index statistics / drift report / supported languages |
| `index facets [-facet=] [-framework=] [-file=] [-limit=]` | Framework constructs by role |
| `index graph [-format=html\|json\|dot\|mermaid] [-o=FILE] [-focus=F] [-depth=N] [-external] [-max-nodes=N]` | Export the dependency graph |
| `version` / `help` | Version with commit and build date / command list |

## Troubleshooting

Start with `githints doctor`. It checks git, the hooks (installed where git runs
them, executable, pointing at a binary that exists and is the one you are
running), the managed blocks, the config, the store's SQLite integrity, the
salt, the HMAC chain, the Merkle anchors, the index and MCP registration
(including whether each project config's command still starts this githints),
and prints a fix for each problem. After an update, most of those fixes are
`githints upgrade`.

Its `recording` line says how well agents keep the log, over the last 20
recorded commits: how many of the files those commits changed an agent
described (`record_change`, `githints record`), how many only the post-commit
hook noticed, and which agents did the describing:

    ok    recording  last 20 commit(s): 47 of 52 changed file(s) described by an agent (90%), 5 by the hook only; client:claude-code 40, client:opencode 7

A client's version is dropped (`client:opencode/1.2` counts as
`client:opencode`), and a record without an agent id counts as `unnamed`. Two
agents describing the same file in one commit both count it. The line is
information, never a warning: files people commit by hand are "by the hook
only" by design. Compare it before and after changing a client, a model or
`AGENTS.md`.

**"githints is not set up in this repository".** Run `githints setup` (or
`init`). Only `init` creates `.githints/`.

**Hooks never run.** If `core.hooksPath` is set, `init` installs there; if it
points inside the repository (husky, lefthook), add `githints hook-run` to your
post-commit hook and `githints hook-precommit` to your pre-commit hook. If you
already had a hook, `githints init -chain` keeps it running first.

**The index has none of a language's files** ("indexed 0 files", "unsupported
files: N"). That language is not in `index.languages`; `githints index` names it
and `githints index languages` marks what is enabled. Use `["auto"]`, or add the
name, then run `githints index`. After the enabled set grows, `doctor` and the
hook ask for one full `githints index`: the hook only rescans files a commit
touched.

**Every row fails `verify`.** The key is derived from the salt and your git
`user.email`, so a change to either fails every row at once, and `verify` says
so. Set the old email back for the repository, or restore the salt with
`githints salt import`. Only if neither is possible, `githints salt rotate -force`.

**"integrity salt missing".** The log has signed rows but this machine has no
salt for it. githints refuses to create a new one, since every row would fail.
Export the salt where it still exists and import it here.

**`merkle anchors` problems.** Rows were changed, deleted or moved after a commit
anchored them. If you did not do it, treat it as tampering.

**The MCP server fails to start (`CONNECTION_CLOSED`, "failed").** The client
cannot find `githints` on its `PATH`. On Windows, a PATH change reaches only
programs started afterwards, and Windows Terminal passes its own launch-time
environment to every new tab: close the terminal app completely, and any open
editor or agent, then reopen it and check that `githints version` works. Or run
`githints setup -update` from a shell where githints is not on `PATH`, which
writes the binary's absolute path into the configs instead.

**The agent does not use githints.** A low `recording` share in
`githints doctor` shows it. Check `githints doctor`'s `mcp` and
`blocks` lines, restart the client, and make sure `AGENTS.md` / `CLAUDE.md`
have the managed block (`githints init` adds it back). When githints is not on
`PATH`, `setup` writes the binary's absolute path into the configs; once that
binary moves or is replaced by another install, `doctor` warns that the config
runs a binary that is gone, or not this one, and `githints setup -update`
rewrites githints' entry (and nothing else) to the current binary. JSONC
configs with comments and global configs are not checked.

**Index links are missing after an upgrade.** Run `githints upgrade`; it
rebuilds the index when it was built by an older version or only ever by
commits.

**`githints update` refuses.** It names the reason: a binary owned by a package
manager or `go install` is updated there; a `dev` build needs `-force`; an older
release needs both `-version` and `-force`; a release without a valid
signature (every release before v0.7.0 has none), a checksum mismatch or an
archive missing from `checksums.txt` is never installed. "cannot write next to" means
the binary is in a directory you cannot write to, such as a root-owned
`/usr/local/bin`: run the `sudo` command it prints (an elevated terminal on
Windows), or reinstall into a directory you own with `GITHINTS_BIN_DIR`. The
installed binary is left as it was. "could not reach GitHub" means
it is offline or blocked (it honors `HTTPS_PROXY`). `githints update -check`
exits 0 when current, 10 when an update is available and 1 on error, for scripts
(2 is a usage error, such as a mistyped flag).

## Uninstall

There are two ways to stop using githints:

- `githints uninstall -keep-data` stops git from tracking new commits (hooks off) but keeps
  the store, salt, agent files, MCP configs and anchors so `githints init`
  starts tracking again instantly.
- `githints uninstall` removes everything githints added to the project. It
  requires `-force` because it deletes the change log and salt.

Both commands are dry-run by default with `-dry-run` and only touch hooks that
were installed by githints; a hook preserved with `init -chain` is restored.
Global MCP configs (Claude Desktop, Windsurf, Cline) are not touched.

```sh
githints uninstall -keep-data     # stop tracking; keep data
githints uninstall -dry-run       # preview full removal
githints uninstall -force         # remove hooks, MCP entries, managed blocks,
                                  # anchors, .githints/ and the salt
```

If you prefer to do it by hand, from the repository root:

```sh
# The hooks, wherever git runs them. If init -chain kept an older hook,
# move it back afterwards (mv post-commit.pre-githints post-commit).
hooks=$(git rev-parse --git-path hooks)
rm "$hooks/post-commit" "$hooks/pre-commit"

# The salt lives outside the repository; remove it before deleting .githints/,
# which holds the id that names it.
rm "$(githints salt path)"

# The store, rendered markdown, index and config.
rm -rf .githints/

# The Merkle anchors (and on the remote too, if you pushed them).
git update-ref -d refs/notes/githints
```

Then delete the `githints (managed)` blocks from `.gitignore`, `AGENTS.md` and
`CLAUDE.md`, and the githints entry from your MCP client configs (for global
ones, `<file>.githints-backup` has the original). Your source tree is otherwise
untouched.
