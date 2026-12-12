# Security Policy

## Supported versions

We support the latest released version of githints. Before 1.0, security fixes
ship in the next patch or minor release rather than being backported.

| Version        | Supported |
| -------------- | --------- |
| latest release | ✅ Yes    |
| anything older | ❌ No     |

## Reporting a vulnerability

If you discover a security issue, please report it privately rather than opening
a public issue.

- Open a [GitHub security advisory](https://github.com/cjrdz/githints/security/advisories/new)
  if you have access to do so.
- Otherwise, email the maintainers directly at the address associated with the
  repository owner.

Please include:

- A clear description of the issue.
- Steps to reproduce (or a proof of concept).
- The affected version(s) and platform(s).
- Any suggested remediation, if you have one.

We will respond as soon as possible and keep you informed as we work toward a
fix. Once a fix is released, we will publish a security advisory and credit the
reporter unless they prefer to remain anonymous.

## Scope

Security reports should focus on the githints tool itself (CLI, MCP server,
integrity chain, local storage, hook behavior). For third-party dependencies,
please report to the upstream project and let us know so we can bump the
vulnerable version.

## What githints defends against

A cloned repository is treated as hostile input. Reports that break any of these
are vulnerabilities:

- **File access stays inside the repository.** githints reads and writes its own
  files through `os.Root` with links refused, so a committed symlink or junction
  cannot make it read, write or delete outside the tree. Repository files it
  reads (`config.json`, `go.mod`, `tsconfig.json`, `package.json`) are
  size-capped and must be regular files.
- **A link is never written through.** Every write into `.githints/` refuses a
  symlink or junction at the target or any parent, and a note may not be a link or
  a hard link, so a committed `CHANGES.md -> store.db` cannot destroy the change
  log.
- **Exports leak nothing of the machine.** `githints export` is built from queries,
  never by copying `.githints/`, so a pack contains no salt, key, repository id or
  path of the machine that made it, and it never writes over or into other files.
- **State from a clone is refused.** A `store.db`, `index.db` or salt that git
  tracks is rejected; a tracked `repo-id` is ignored.
- **Recorded text cannot become markup, terminal control or code.** Summaries,
  file names and symbol names are neutralized before they reach markdown, a
  terminal, an MCP response or the graph viewer.
- **Repository config cannot run programs.** git runs without external diff or
  textconv drivers; the hook script never interpolates the binary path into
  code.
- **Edited, deleted or re-signed history is detected** by `githints verify`
  through the Merkle anchors, within the limits below.

## Threat model

The one-page summary, with each threat and where it is handled, is
[docs/threat-model.md](docs/threat-model.md). The detail follows.

githints is a local, single-user tool. Everything below is a known and accepted
limit, not a bug — reports about these are welcome as design discussion but will
not be treated as vulnerabilities.

**The integrity chain does not defend against the same OS user.** The HMAC salt
is stored with `0600` permissions in a per-user directory, so any process running
as you can read it and forge a chain from scratch. The compensating control is
the Merkle anchor written to `refs/notes/githints` after every commit, which
`githints verify` recomputes and compares. Each note pins that commit's rows and
a high-water mark over the whole log, so editing, deleting, or re-pointing an
anchored row fails verify. Forging the database is easy, but forging it *and*
rewriting a note that has already been pushed is not -- and git does not push
notes by default, so push them yourself (`githints anchors push`, which
`githints doctor` reminds you of) if you want the anchor to exist anywhere but
your own machine. Rows recorded
since the last commit are not anchored yet. Treat the chain as
tamper-**evident**, not tamper-proof.

**`commit_hash` is not covered by the row signature.** It is assigned after
insert, when the post-commit hook claims a pending row, so it cannot be part of
the payload the row was signed with. An attacker with database write access can
re-point a row at a different commit without breaking the chain. The Merkle note
is again what catches this. `clock_tamper_warning` *is* covered, as of the change
that added it — clearing it now breaks the signature.

**Secret scanning is a backstop, not a control.** `internal/secrets` recognizes
credential shapes with a fixed, distinctive prefix: AWS access key ids, GitHub
classic and fine-grained tokens, Slack tokens, Anthropic, OpenAI and Google API
keys, Stripe live keys, PEM and PGP private keys, and JWTs. Generic `API_KEY=`
assignments, passwords, and database connection strings pass through into
stored summaries and rendered markdown. Do not rely on it.

**`get_diff` redacts, it does not withhold.** Diffs are passed through the same
scrubber used before anything reaches a local model: hunks belonging to
credential-carrying paths are replaced wholesale, and lines matching a known
secret shape are replaced individually. Anything the scrubber does not recognize
reaches the agent. If a repository holds secrets that must never be shown to a
model, keep them out of the working tree.

**`.githints/config.json` is repository content.** It can therefore arrive in a
clone. It holds only index settings, whose limits have fixed ceilings, and
nothing in it can make githints open a network connection: the MCP server
speaks over stdio, and githints has no network access except when you run
`githints update`. That command lives in `internal/update`, the only package
that imports `net/http` (`TestOnlyUpdateImportsNetHTTP` fails otherwise); it
never runs from a hook, the MCP server, `doctor`, `brief` or `init`. It talks
https to github.com and GitHub's release-asset hosts only, refuses a redirect
anywhere else, caps every response, and installs nothing whose SHA-256 does not
match the release's `checksums.txt`, and no `checksums.txt` that is not signed
with the maintainer's offline release key (`checksums.txt.minisig`, from v0.7.0
on; the public key is built into githints and the install scripts).

**Notes are not integrity-checked.** Nothing signs a note in `.githints/notes/`:
whoever can write that directory can write a note. githints scans notes for
credentials, refuses links, bounds them, never renders them as markup and labels
every listing as unsigned data, but a persuasive note is still text the next model
reads. The files are markdown, so a previewer or an editor with plugins can fetch
images or run embedded content from a note you did not write: open untrusted notes
as text. An export pack carries them verbatim for the same reason, and says so.

**An export pack is a snapshot, not evidence.** It is not signed; its manifest
hashes only detect accidents. `githints verify` in the repository, and the log
root in the manifest compared with the newest anchor note, are the checks.

**Mixed versions on one store are not supported.** A version that predates
outcomes does not know their signed fields, reports those rows as tampered, and an
old post-commit hook can claim them and write an anchor the new version flags
permanently. Upgrade every copy together; see the upgrade notes in the [changelog](CHANGELOG.md).

**Prompt injection between agents is not solved.** Summaries are written by one
agent and read back by another. Recalled text is flattened to one line per field
and labelled as data rather than instructions, and the markdown renderers escape
it, but a sufficiently persuasive summary is still a summary the next model reads.

**Salt location is environment-controlled.** `GITHINTS_SALT_DIR` relocates — and
therefore chooses — the integrity key. Anyone who can set your environment has
already won; this is noted only so it is not a surprise.
