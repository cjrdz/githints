# githints

![CI](https://github.com/cjrdz/githints/actions/workflows/ci.yml/badge.svg)
[![GitHub release](https://img.shields.io/github/v/release/cjrdz/githints?sort=semver)](https://github.com/cjrdz/githints/releases)
[![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)
[![Go Report Card](https://goreportcard.com/badge/github.com/cjrdz/githints)](https://goreportcard.com/report/github.com/cjrdz/githints)
[![githints MCP server on Glama](https://glama.ai/mcp/servers/cjrdz/githints/badges/score.svg)](https://glama.ai/mcp/servers/cjrdz/githints)

Local change tracking for AI coding agents.

githints keeps a small, tamper-evident SQLite journal of what changed in a
repository and **why**, plus a structural index of its code, and serves both to
any agent over MCP or from the command line. The next agent (or person) to open
the repository can catch up on intent instead of re-deriving it from diffs.

Everything stays on your machine: no service, no account, and no network access
except when you run `githints update`.

## Quick start

```sh
# 1. Install (Linux / macOS; Windows: irm https://raw.githubusercontent.com/cjrdz/githints/main/install.ps1 | iex)
curl -fsSL https://raw.githubusercontent.com/cjrdz/githints/main/install.sh | sh

# 2. In the repository you want tracked
githints setup

# 3. Restart your agent, then check
githints doctor
```

`setup` installs the git hooks, creates `.githints/`, writes the agent
instructions into `AGENTS.md` and `CLAUDE.md`, and registers the MCP server with
every client it detects: Claude Code, Pi, opencode, Codex, VS Code (Copilot),
Cursor, Zed, Kiro, Gemini CLI, JetBrains Junie and Continue. From then on an
agent starts each session with `get_session_context` and records each change it
makes. `githints setup -skill -clients=claude,codex` also installs the workflow
as an [Agent Skill](docs/usage.md#the-agent-skill). Claude Code users can
instead install both the skill and the server as a
[plugin](docs/usage.md#the-claude-code-plugin):
`claude plugin marketplace add cjrdz/githints`, then
`claude plugin install githints@githints --scope project`.

Releases are signed: the install script checks the signature when
[minisign](https://jedisct1.github.io/minisign/) is installed, and
`githints update` always does. Native packages (Arch, Debian, Fedora, Alpine),
building from source and manual client setup are in the
[usage guide](docs/usage.md).

## What the next session sees

One agent cached auth tokens to cut latency; it broke logout on other replicas
and was reverted. A second agent, in another client, verified tokens locally
instead, and started on rate limiting. This is what a third session gets.

From git alone:

```text
841f3d1 auth: verify tokens locally
940de1a Revert "speed up auth"
af3ac82 speed up auth
```

From `get_session_context` (or `githints brief`):

```text
Attempts that failed, only partly worked, or were reverted (do not repeat blindly):
- #5 auth/token.go: Cache validated tokens in a process-local map for five minutes → failed: A revoked token stayed valid for up to five minutes on the other replicas: QA could still check out after logging out. Reverted.

Uncommitted (1 recorded, not yet in a commit):
- #11 main.go: Started per-client rate limiting around auth.Validate; limiter not wired in yet

Recent commits and the files they touched:
- 841f3d1c (2026-12-13): auth/token.go, auth/keys.go — Validate tokens locally against the auth service's public keys, with a revocation deny list
- 940de1af (2026-12-13): auth/token.go
- af3ac827 (2026-12-13): auth/token.go — Cache validated tokens in a process-local map for five minutes
```

And before editing `auth/token.go`, from `query_changes(file="auth/token.go")`
(or `githints log -file=auth/token.go`):

```text
#9 auth/token.go (agent, main, codex, 841f3d1c): Validate tokens locally against the auth service's public keys, with a revocation deny list
    why: Caching validated tokens (#5) let revoked tokens through on other replicas. Local signature checks drop the per-request call without that window.
#6 auth/token.go (fallback, main, 940de1af): Change detected by git hook (no AI summary recorded for this commit).
#5 auth/token.go (agent, main, claude-code, af3ac827): Cache validated tokens in a process-local map for five minutes
    why: Profiling showed the call to the auth service was 40% of request latency on /checkout
    outcome: failed — A revoked token stayed valid for up to five minutes on the other replicas: QA could still check out after logging out. Reverted.
```

This is githints 0.7.0's output on a scratch repository, trimmed of
timestamps, the brief's header line and the two commits that set the repository
up. The records were made with `githints record` to script the scenario; an
agent makes the same ones through MCP. The revert commit had no record, so the hook wrote the fallback row.
[`scripts/readme-demo.sh`](scripts/readme-demo.sh) rebuilds it.

## How it compares

githints does not replace any of these; it records what they leave out.

| | Per file | Says why | Keeps failed attempts | Written when | Checked for tampering |
| --- | --- | --- | --- | --- | --- |
| Commit messages and PR descriptions | per commit | sometimes | the commit, not why it failed; gone once squashed | at commit time | signed commits only |
| Instruction and memory files (`AGENTS.md`, client memory) | no | yes, as rules | rarely | when someone edits them | no |
| Session transcripts | no | buried in the conversation | in that session only | continuously | no |
| Architecture decision records | no | yes | sometimes | for big decisions | no |
| **githints** | **yes, one record per file per change** | **yes: a reason per record, and hints when it is missing or thin** | **yes, outcomes and auto-detected reverts** | **right after each edit** | **yes: HMAC chain and Merkle anchors in git notes** |

It is local, works in every MCP client (and from the CLI where there is none),
and its read tools treat everything recorded as data, never instructions. The
[threat model](docs/threat-model.md) says what the integrity checks do and do
not prove.

## What it does

- **Records why code changed.** Agents call `record_change` after editing; the
  post-commit hook ties each record to its commit and writes a fallback entry for
  anything left undescribed. A pre-commit gate can warn or block when a staged
  file has no record.
- **Nudges agents to record well.** A thin record comes back with hints (no
  reason, a generic summary), tool results mention files changed this session
  without a record, and every row names the MCP client that wrote it.
- **Keeps the record honest.** Rows are HMAC-chained, timestamps are checked for
  clock tampering, and each commit anchors a Merkle root in git notes that
  `githints verify` checks, so edited, deleted or re-signed history is detected.
- **Remembers how it turned out.** `record_outcome` marks a change worked, partial,
  failed or reverted, and a `git revert` is noticed automatically, so the next
  agent does not repeat an attempt that failed.
- **Starts each session informed.** `get_session_context` and `githints brief`
  end with one token-budgeted digest: failed attempts, uncommitted work, recent
  commits, what imports the files changed lately, and files that change together.
- **Keeps notes.** Markdown notes in `.githints/notes/` hold what a change log
  cannot (why an approach was chosen, a plan), with search, wikilinks and an
  offline viewer. They are private and not integrity-checked.
- **Exports for people and notebooks.** `githints export` writes JSONL, CSV, a
  full changelog, per-file hints, notes and a manifest with hashes, plus an
  optional DuckDB script, without ever copying the integrity salt.
- **Indexes the code.** A regenerable index of symbols, imports and framework
  roles (routes, models, components, controllers, jobs...) across Go,
  TypeScript/JavaScript, Vue, Svelte, Astro, Python, Rust, Java, Kotlin, Swift,
  Dart, Ruby, C#, PHP, C, C++, SQL and Prisma, CSS, Sass and Less (Tailwind,
  Bootstrap, Bulma, Foundation, Pico), plus Dockerfiles, CI workflows,
  Kubernetes, Terraform, Make and CMake, with imports resolved per package so
  monorepos connect. Every supported language is on by default. Framework packs
  cover the common web, mobile (Android, iOS, Flutter, React Native) and desktop
  (Electron, Tauri, SwiftUI, Qt) stacks. The post-commit hook keeps it current
  for the cost of the files a commit touched, so an agent can ask where a route
  or model lives instead of reading files to find out.
- **Shows the dependency graph.** `githints index graph` writes an offline,
  interactive HTML viewer; Mermaid, Graphviz and JSON exports are one flag away.
- **Works with any MCP client**, with standard tool annotations (read-only,
  append, destructive) and CLI equivalents for every read tool.
- **Updates itself.** `githints update` installs a signed, checksum-verified release
  (the only command that uses the network); `githints upgrade` brings each
  repository's hooks, agent instructions and index in line with it.

## Documentation

| Document | For |
| --- | --- |
| [Usage guide](docs/usage.md) | Installing, setting up clients, daily workflow, the index and graph, configuration, what to commit, troubleshooting |
| [Architecture](docs/architecture.md) | Data model, write paths, integrity and security design, package layout |
| [Extending the index](docs/extensibility.md) | Adding a language or a framework detector |
| [Changelog](CHANGELOG.md) | What changed in each release, and what to do when upgrading |
| [Roadmap](docs/roadmap.md) | What is planned and what was decided against |
| [Contributing](CONTRIBUTING.md) | Building, testing, conventions, releases |
| [Threat model](docs/threat-model.md) | What githints protects, from whom, and the checks you can run |
| [Security policy](SECURITY.md) | Reporting vulnerabilities, the threat model in detail |
| [AGENTS.md](AGENTS.md) | The rules agents follow in this repository |

## CLI at a glance

```sh
githints setup                  # set up the repo and register MCP clients
githints setup -skill           # also install the agent skill for the named clients
githints doctor                 # check the whole setup; prints a fix for each problem
githints update [-check]        # install the latest verified release (the only network command)
githints upgrade [-dry-run]     # refresh this repo's hooks, managed blocks and index after an update
githints uninstall -keep-data   # stop tracking: remove hooks, keep data
githints uninstall -force       # full removal: hooks, configs, .githints/, salt

githints record -file=F -summary=S [-reason=R]   # record a change by hand
githints log [-file=F] [-query=Q] [-since=T] [-until=T]   # the change log; filters combine
githints diff -file=F           # the real, redacted diff
githints review                 # how deep a review the staged change needs; review record signs one
githints outcome -id=N -state=failed -note=...   # how change #N turned out
githints brief                  # the session-start digest
githints note record|search|get|list             # markdown notes in .githints/notes/
githints export -o DIR [-duckdb]                 # log, hints and notes as files

githints verify                 # check the HMAC chain, rendered markdown and Merkle anchors
githints index                  # rebuild the structural index
githints index graph            # offline dependency-graph viewer (.githints/graph.html)

githints help                   # every command; any command takes -h
```

The [usage guide](docs/usage.md#cli-reference) has the full reference.

## Platforms

Linux, macOS and Windows (with [Git for Windows](https://gitforwindows.org/)),
on amd64 and arm64. `git` must be on `PATH`.

## License

Apache License 2.0 — see [LICENSE](LICENSE) and [NOTICE](NOTICE). The
githints name is not licensed with the code; see [TRADEMARKS.md](TRADEMARKS.md).
