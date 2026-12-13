#!/bin/sh
# Run one benchmark task with one agent, with or without the githints skill.
#
#   bench/skill/run.sh AGENT MODE TASK [OUT]
#
#   AGENT  claude | opencode, or, to check the harness itself without
#          an agent: none (changes nothing) | reference (applies the
#          task's solution.sh)
#   MODE   skill | noskill: with or without the skill, beside the AGENTS.md
#          and CLAUDE.md instructions setup writes
#          bare-skill | bare: the same with those two files removed, so the
#          MCP server's own instructions (and the skill) are all there is
#   TASK   a directory name under bench/skill/tasks
#   OUT    where runs are kept (default: ${TMPDIR:-/tmp}/githints-bench)
#
# GITHINTS is the githints binary to use (default: githints on PATH). Each run
# gets a fresh repository and its own salt directory under OUT; nothing is
# written anywhere else. See bench/skill/README.md for what is measured.
set -eu

here=$(cd "$(dirname "$0")" && pwd)
[ $# -ge 3 ] || { sed -n '2,14p' "$0" >&2; exit 2; }
agent=$1 mode=$2 task=$3
out=${4:-${TMPDIR:-/tmp}/githints-bench}
G=${GITHINTS:-$(command -v githints)}
[ -x "$G" ] || { echo "run.sh: no githints binary (set GITHINTS)" >&2; exit 2; }
G=$(cd "$(dirname "$G")" && pwd)/$(basename "$G")
case "$agent" in claude | opencode | none | reference) : ;; *) echo "run.sh: unknown agent $agent" >&2; exit 2 ;; esac
case "$mode" in skill | noskill | bare-skill | bare) : ;; *) echo "run.sh: mode is skill, noskill, bare-skill or bare" >&2; exit 2 ;; esac
tdir=$here/tasks/$task
[ -f "$tdir/prompt.txt" ] || { echo "run.sh: no task $task" >&2; exit 2; }

run=$agent-$mode
art=$out/$task/$run
repo=$art/repo
rm -rf "$art"
mkdir -p "$repo"
GITHINTS_SALT_DIR=$art/salt
# setup writes the bare command `githints` into the MCP config when one is on
# PATH, so the build under test goes first on PATH under that name: the hooks,
# the MCP server and the agent's shell all run it, not an installed githints.
mkdir -p "$art/bin"
ln -s "$G" "$art/bin/githints"
PATH=$art/bin:$PATH
G=$art/bin/githints
export GITHINTS_SALT_DIR G PATH
cd "$repo"

git init -q -b main
git config user.name "Bench"
git config user.email bench@example.invalid
git config commit.gpgsign false
printf 'module example.com/app\n\ngo 1.26\n' >go.mod
git add -A && git commit -q -m "initial"

clients=claude
[ "$agent" = opencode ] && clients=opencode
case "$mode" in
*skill) "$G" setup -clients="$clients" -skill >"$art/setup.log" 2>&1 ;;
*) "$G" setup -clients="$clients" >"$art/setup.log" 2>&1 ;;
esac
case "$mode" in bare*) rm -f AGENTS.md CLAUDE.md ;; esac
. "$here/lib.sh"
commit "chore: set up githints"
. "$tdir/seed.sh"
base=$(git rev-parse HEAD)

prompt=$(cat "$tdir/prompt.txt")
start=$(date +%s)
set +e
case "$agent" in
claude)
	# Your own settings, hooks and MCP servers stay out: only this
	# repository's settings and its githints server. Shell access is go only.
	env -u CLAUDECODE -u CLAUDE_CODE_ENTRYPOINT -u CLAUDE_CODE_SESSION_ID -u CLAUDE_CODE_CHILD_SESSION \
		claude -p "$prompt" --output-format stream-json --verbose \
		--setting-sources project,local --strict-mcp-config --mcp-config .mcp.json \
		--no-session-persistence --max-turns "${BENCH_MAX_TURNS:-40}" --max-budget-usd "${BENCH_MAX_BUDGET:-2}" \
		--allowedTools 'Read' 'Edit' 'Write' 'Glob' 'Grep' 'Skill' 'mcp__githints__*' \
		'Bash(go build:*)' 'Bash(go test:*)' 'Bash(go vet:*)' 'Bash(gofmt:*)' 'Bash(git status:*)' 'Bash(git diff:*)' \
		${BENCH_MODEL:+--model "$BENCH_MODEL"} \
		</dev/null >"$art/transcript.jsonl" 2>"$art/agent.err"
	;;
none) : ;;
reference) (. "$tdir/solution.sh") >"$art/transcript.jsonl" 2>"$art/agent.err" ;;
opencode)
	opencode run --format json ${BENCH_MODEL:+--model "$BENCH_MODEL"} "$prompt" \
		</dev/null >"$art/transcript.jsonl" 2>"$art/agent.err"
	;;
esac
status=$?
set -e
end=$(date +%s)

# Commit whatever the agent left, through the hooks: a file it changed without
# a record gets a fallback row, which is what the recorded rate counts.
git add -A
git commit -q -m "bench: agent work" >/dev/null 2>&1 || true
head=$(git rev-parse HEAD)
git diff --name-only "$base" "$head" >"$art/changed.txt"

pass=0
if (. "$here/lib.sh" && . "$tdir/check.sh") >"$art/check.log" 2>&1; then pass=1; fi
"$G" export -o "$art/export" >/dev/null 2>&1 || true

cat >"$art/meta.json" <<JSON
{"task": "$task", "agent": "$agent", "mode": "$mode", "exit": $status, "seconds": $((end - start)),
 "base": "$base", "head": "$head", "pass": $pass, "githints": "$("$G" version)"}
JSON
echo "$task $run: exit $status, check $([ $pass = 1 ] && echo pass || echo FAIL), $((end - start))s"
