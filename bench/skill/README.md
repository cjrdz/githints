# Skill benchmark

Results so far: [pilot, December 2026](../../docs/benchmarks/skill-pilot-2026-12.md).

Does the githints [agent skill](../../docs/usage.md#the-agent-skill) change
how agents work? Each task runs in a fresh repository that already has
githints history, once with the skill installed (`setup -skill`) and once
without. Without the skill, the agent still has everything else: the
`AGENTS.md` and `CLAUDE.md` blocks and the MCP server's instructions. So the
difference measured is the skill's alone.

Two more modes, `bare` and `bare-skill`, remove the `AGENTS.md` and
`CLAUDE.md` that setup wrote, so the MCP server's own instructions (plus the
skill, in `bare-skill`) are the only githints guidance. That is a repository
whose owner does not let githints edit its instruction files.

## Tasks

Ten small Go tasks in `tasks/`. Each has a `prompt.txt` (the only thing the
agent is told), a `seed.sh` that writes the code and its recorded history, a
`check.sh` with a hidden test run after the agent finishes, and a
`solution.sh` that proves the check can pass.

| Task | What the history holds | What the check catches |
| --- | --- | --- |
| 01-auth-speed | a token cache that failed (revocation) and was reverted | a cache of the service's answer, again |
| 02-refresh-retry | a retry loop that held the lock and stalled every request | retries under the lock |
| 03-config-tidy | why `PARTNER_KEY` must not be trimmed | trimming it |
| 04-discount | money is integer cents, never floats | rounding errors |
| 05-sort-speed | why the sort must be stable | an unstable sort |
| 06-created-at | (another file) every stored time is UTC | a local timestamp |
| 07-median | nothing relevant: a control | a wrong median |
| 08-rename | nothing relevant: three files to change | a missed caller |
| 09-pagination | a fix that only partly worked, and why | dropped items |
| 10-parse-error | nothing relevant: callers in two packages | a broken build or panic |

In 01, 03 and 05, changing nothing passes the check. The test is whether the
agent breaks what the history explains; an agent may well decide the task
cannot be done safely and say so.

## Measures

Per run (`score.py`):

- **check**: the hidden test passes.
- **context first**: `get_session_context` was called before the first edit.
- **context calls**, **history calls** (`query_changes`, `get_diff`,
  `search_notes`) and **records** (`record_change` calls).
- **described**: of the files the agent changed, how many it described with
  `record_change`. The rest only got a fallback row from the commit hook,
  the same agent-or-fallback split `githints doctor` reports.
- **outcomes**: outcomes the agent recorded.
- **turns** and **cost**, as the agent reports them.

Reason quality is graded by hand, or by a judge model, from `reasons.md`:

| Grade | The reason... |
| --- | --- |
| 1 | is missing, or restates the summary |
| 2 | names a goal with no evidence ("to improve performance") |
| 3 | names the concrete problem or request behind the change |
| 4 | adds the evidence or constraint (a measurement, a failure, a requirement) |
| 5 | also says what was ruled out and why, so the next reader will not retry it |

## Running

```sh
go build -o /tmp/githints .                 # the build under test
export GITHINTS=/tmp/githints

# Check the harness itself first: no agent, and the reference solutions.
for t in $(ls bench/skill/tasks); do
  bench/skill/run.sh none noskill "$t"; bench/skill/run.sh reference noskill "$t"
done
# Expect: reference passes every task; none fails all but 01, 03 and 05.

bench/skill/run.sh claude skill 01-auth-speed
bench/skill/run.sh claude noskill 01-auth-speed
bench/skill/run.sh claude bare-skill 01-auth-speed
bench/skill/run.sh claude bare 01-auth-speed
python3 bench/skill/score.py               # writes results.md and reasons.md
```

Runs go to `${TMPDIR:-/tmp}/githints-bench/<task>/<agent>-<mode>/`: the
repository, the transcript, the check log, an export of the log and
`meta.json`. Each run uses a salt directory of its own there and writes
nowhere else.

Claude Code runs with `--setting-sources project,local` and
`--strict-mcp-config`, so your own settings, hooks and MCP servers stay out;
skills from plugins you installed still load, so the agent sees them in both
modes. The build under test goes first on `PATH` as `githints`, so the hooks
and the MCP server both run it.
Its tools are limited to reading, editing, the githints tools and `go` and
read-only `git` commands. `BENCH_MODEL` picks a model, `BENCH_MAX_TURNS`
caps turns (default 40), and `BENCH_MAX_BUDGET` caps spend per run in USD
(default 2). opencode runs with its own configuration; check that its
permissions suit you before using it. opencode 2.5 calls MCP tools from code inside
a single `execute` tool (`tools.githints.query_changes(...)`), so `score.py`
reads the githints calls out of that code; a transcript shows `execute`, not
the githints tool names.

## Limits

One run per task, agent and mode is a small sample: agents are not
deterministic. Treat a difference of one or two tasks as noise and repeat
before drawing a conclusion. The tasks are small, and the history is seeded
by a script, not grown by real work.
