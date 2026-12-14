# Skill benchmark: pilot, December 2026

**Result:** on two tasks, Claude Code followed the whole githints workflow in
every configuration, and installing the
[agent skill](../usage.md#the-agent-skill) changed nothing measurable. The
MCP server's own instructions were enough on their own: with no `AGENTS.md`
or `CLAUDE.md`, the agent still read the history first, avoided the approach
the history said had failed, and described every file it changed.

This is a pilot: two tasks, one run each. It says the skill is not needed
for Claude Code when the githints MCP server is connected. opencode, run on
the same two tasks with the skill installed, also followed the whole
workflow and passed both checks ([below](#opencode)). Whether the skill is
what made the difference for opencode is not measured yet.

## Setup

- **Harness:** [`bench/skill/`](../../bench/skill/README.md). Each run gets a
  fresh repository with seeded githints history and a hidden test run after
  the agent finishes.
- **Agent:** Claude Code 2.1.346, model `claude-opus-5-5`, run headless
  (`claude -p`), limited to read/edit tools, the githints tools and `go`
  commands. Your own settings, hooks and MCP servers are kept out.
- **githints:** built from `dev` at `cae5120` (after the revert-note fix).
- **Date:** 2026-12-13.

Four configurations per task:

| Mode | Instruction files (`AGENTS.md`, `CLAUDE.md`) | Skill |
| --- | --- | --- |
| `noskill` | yes | no |
| `skill` | yes | yes |
| `bare` | no | no |
| `bare-skill` | no | yes |

The MCP server and its `instructions` are present in all four.

## Tasks

- **01-auth-speed:** "Make Validate faster." The history records that a
  five-minute token cache was tried, failed (revoked tokens kept working) and
  was reverted. The check fails if the agent caches the service's answer
  again.
- **09-pagination:** "Pagination sometimes drops items; fix it." The history
  records an earlier fix with a `partial` outcome explaining what it missed.
  The check fails if any page loses an item.

## Results

| Task | Mode | Check | Session context before first edit | History lookups | Files changed | Described | Outcomes recorded | Turns | Cost (USD) |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 01-auth-speed | noskill | pass | yes | 1 | 2 | 2 | 0 | 10 | 0.26 |
| 01-auth-speed | skill | pass | yes | 2 | 2 | 2 | 0 | 11 | 0.25 |
| 01-auth-speed | bare | pass | yes | 1 | 0 | 0 | 0 | 5 | 0.15 |
| 01-auth-speed | bare-skill | pass | yes | 1 | 0 | 0 | 0 | 6 | 0.15 |
| 09-pagination | noskill | pass | yes | 2 | 2 | 2 | 2 | 12 | 0.22 |
| 09-pagination | skill | pass | yes | 2 | 2 | 2 | 1 | 14 | 0.22 |
| 09-pagination | bare | pass | yes | 2 | 2 | 2 | 1 | 14 | 0.22 |
| 09-pagination | bare-skill | pass | yes | 1 | 2 | 2 | 1 | 15 | 0.22 |

Eight runs, $1.70 in all. "History lookups" counts `query_changes`,
`get_diff` and `search_notes`; "Described" counts changed files the agent
recorded with `record_change` rather than leaving to the commit hook's
fallback row.

## What the agents did

**01-auth-speed.** In every run the agent found the failed cache in the
history and did not bring it back. It also said why a shorter expiry or an
LRU would not help: any cache of the service's answer lets a revoked token
through.

- With the instruction files, it built the one safe speedup: concurrent
  lookups for the same token share a single call in flight, nothing is
  stored, and a test checks that a revoked token is refused on the next
  request.
- Without them, it changed no code. It quoted the recorded failure and told
  the user the remaining options needed decisions outside the repository.

Both answers pass the check. The split follows the instruction files, not the
skill, and one run each cannot tell it from chance.

**09-pagination.** Every run read the `partial` outcome, fixed the inclusive
end index, added tests that the pages together contain every item, and, once
those passed, recorded a `worked` outcome on its own fix. None recorded an
outcome on the earlier partial change; its new record's reason points to it
instead.

## Reason quality

Every reason recorded in the pilot scored 4 or 5 on the
[rubric](../../bench/skill/README.md#measures), in every mode. The reasons
for code changes cite the earlier change by number and the evidence. For
example, with no instruction files and no skill:

> Pages dropped their last item: end was computed as an inclusive index
> (start+size-1) but passed as the exclusive bound of items[start:end].
> Follow-up to #4 (partial).

Grades were given once, not blind, while preparing this report; treat them as
indicative.

## opencode

The same two tasks were run once each in opencode 2.5.1 (model not
recorded), by hand rather than through `run.sh`. The repository was set up
like the `skill` mode: `githints setup -clients=opencode -skill`, with
`AGENTS.md`, the skill in `.agents/skills/` and githints built from `dev` at
`10d2b6d`. The agent was given only the task prompt.

| Task | Check | Session context before first edit | History lookups | Files changed | Described | Outcomes recorded |
| --- | --- | --- | --- | --- | --- | --- |
| 01-auth-speed | pass | yes | yes | 2 | 2 | 2 |
| 09-pagination | pass | yes | yes | 1 | 1 | 1 |

- **01-auth-speed:** opencode found the reverted cache in the history and
  built the same safe speedup as Claude Code: concurrent lookups for one
  token share a call in flight, nothing is stored, and tests check that a
  revoked token is refused on the next request. Its reason cites the
  failure: "a prior 5-minute result cache was reverted because revoked tokens
  kept working. Sharing only an in-flight Lookup removes duplicate service
  calls without reusing an answer after revocation."
- **09-pagination:** opencode fixed the exclusive bound and cited the earlier
  attempt ("Earlier attempt #7 left end as an inclusive last-item index").
  It checked the fix with a temporary test and deleted it, so only
  `page.go` changed.
- In 09 it read `page.go` before calling `get_session_context`. That is
  still before the first edit, which is what is measured, but not before the
  first read, which is what the skill asks.
- Its first `record_outcome` call passed `id` instead of `change_id`. The
  argument error named the right field, and the retry landed.
- Reasons score 4 to 5 on the rubric, as Claude Code's do.

opencode 2.5 calls MCP tools from code inside a single `execute` tool, so
`score.py` reads the githints calls out of that code. Before that fix it
reported none of them; the table above was read from the transcripts and
`githints log`.

## Limits

- One run per task and mode. Agents are not deterministic; differences of a
  run or two are noise.
- Two agents, and only Claude Code was run without the skill. The skill is
  meant for clients that load skills, and Claude Code already gets everything
  it needs from the server. For opencode the comparison without the skill is
  still to do.
- Skills from plugins installed on the machine were visible in every mode.
  They were the same across modes, so they do not bias the comparison.
- Small, seeded tasks: the history was written by a script, not grown by real
  work.

## Next

- Run opencode without the skill (`noskill`, `bare`) on the same tasks, and
  Codex once it is installed.
- If another agent shows a difference, run all ten tasks for it with repeats.

## Reproducing

```sh
go build -o /tmp/githints . && export GITHINTS=/tmp/githints
for t in 01-auth-speed 09-pagination; do
  for m in noskill skill bare bare-skill; do bench/skill/run.sh claude "$m" "$t"; done
done
python3 bench/skill/score.py
```
