#!/usr/bin/env python3
"""Score benchmark runs made by run.sh.

    python3 bench/skill/score.py [OUT]

Reads every OUT/<task>/<agent>-<mode>/ and writes OUT/results.md (one row per
run and a summary per agent and mode) and OUT/reasons.md (every reason the
agents recorded, to grade with the rubric in bench/skill/README.md).
Standard library only.
"""
import json
import os
import re
import sys
from collections import defaultdict

EDIT_TOOLS = {"Edit", "Write", "MultiEdit", "NotebookEdit", "edit", "write", "patch", "apply_patch"}
# Files githints or the runner manage; they are not the agent's work.
NOT_WORK = (".githints/", "AGENTS.md", "CLAUDE.md", ".gitignore", ".mcp.json",
            "opencode.json", ".claude/", ".agents/")


def tool_name(name):
    """mcp__githints__get_session_context and githints_get_session_context -> get_session_context."""
    for prefix in ("mcp__githints__", "githints_"):
        if name.startswith(prefix):
            return name[len(prefix):]
    return name


# opencode's Code Mode runs MCP tools from code inside one "execute" tool:
# tools.githints.get_session_context(), tools["githints"]["record_change"](...)
# or tools.githints["query_changes"](...).
CODE_CALL = re.compile(
    r"""tools\s*(?:\.\s*githints|\[\s*["']githints["']\s*\])"""
    r"""\s*(?:\.\s*([A-Za-z_]\w*)|\[\s*["']([A-Za-z_]\w*)["']\s*\])\s*\("""
)


def code_calls(code):
    """githints tool names called from opencode Code Mode code, in order."""
    return [a or b for a, b in CODE_CALL.findall(code)]


def read_transcript(path):
    """Return (tool calls in order, cost in USD or None, turns or None)."""
    calls, cost, turns = [], None, None
    if not os.path.exists(path):
        return calls, cost, turns
    with open(path, encoding="utf-8", errors="replace") as f:
        for line in f:
            try:
                ev = json.loads(line)
            except ValueError:
                continue
            if not isinstance(ev, dict):
                continue
            if ev.get("type") == "assistant":  # Claude Code stream-json
                for part in (ev.get("message") or {}).get("content") or []:
                    if isinstance(part, dict) and part.get("type") == "tool_use":
                        calls.append(tool_name(str(part.get("name", ""))))
            elif ev.get("type") == "result":
                cost = ev.get("total_cost_usd", cost)
                turns = ev.get("num_turns", turns)
            elif ev.get("type") == "tool_use":  # opencode --format json
                part = ev.get("part") or {}
                if part.get("tool") == "execute":
                    code = ((part.get("state") or {}).get("input") or {}).get("code")
                    if isinstance(code, str):
                        calls.extend(code_calls(code))
                elif part.get("tool"):
                    calls.append(tool_name(str(part["tool"])))
    return calls, cost, turns


def read_rows(path):
    rows = []
    if os.path.exists(path):
        with open(path, encoding="utf-8") as f:
            rows = [json.loads(l) for l in f if l.strip()]
    return rows


def score_run(d):
    meta = json.load(open(os.path.join(d, "meta.json"), encoding="utf-8"))
    calls, cost, turns = read_transcript(os.path.join(d, "transcript.jsonl"))
    rows = read_rows(os.path.join(d, "export", "changes.jsonl"))
    changed = [l.strip() for l in open(os.path.join(d, "changed.txt"), encoding="utf-8") if l.strip()]
    work = [f for f in changed if not f.startswith(NOT_WORK)]

    first_edit = next((i for i, c in enumerate(calls) if c in EDIT_TOOLS), len(calls))
    ctx = [i for i, c in enumerate(calls) if c == "get_session_context"]
    head = meta["head"]
    mine = [r for r in rows if r.get("agent_id") != "earlier-session"]
    described = {r["file_path"] for r in mine
                 if r.get("kind") in ("", "change") and r.get("source") == "agent" and r.get("commit_hash") == head}
    return {
        **meta,
        "calls": len(calls),
        "context_calls": len(ctx),
        "context_first": bool(ctx) and ctx[0] < first_edit,
        "history_calls": sum(c in ("query_changes", "get_diff", "search_notes") for c in calls),
        "records": sum(c == "record_change" for c in calls),
        "work_files": len(work),
        "described": len([f for f in work if f in described]),
        "outcomes": sum(1 for r in mine if r.get("kind") == "outcome" and r.get("source") == "agent"),
        "cost": cost,
        "turns": turns,
        "reasons": [(r["file_path"], r.get("summary", ""), r.get("reason", ""))
                    for r in mine if r.get("kind") in ("", "change") and r.get("source") == "agent"],
    }


def pct(n, d):
    return "-" if d == 0 else f"{100 * n / d:.0f}%"


def main():
    out = sys.argv[1] if len(sys.argv) > 1 else os.path.join(os.environ.get("TMPDIR", "/tmp"), "githints-bench")
    runs = []
    for task in sorted(os.listdir(out)):
        tdir = os.path.join(out, task)
        if not os.path.isdir(tdir):
            continue
        for run in sorted(os.listdir(tdir)):
            d = os.path.join(tdir, run)
            if os.path.exists(os.path.join(d, "meta.json")):
                runs.append(score_run(d))

    lines = ["# Skill benchmark results", "",
             "| Task | Agent | Mode | Check | Context first | Context calls | History calls | Work files | Described | Outcomes | Turns | Cost (USD) |",
             "| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |"]
    for r in runs:
        row = dict(r, chk="pass" if r["pass"] else "FAIL", cf="yes" if r["context_first"] else "no",
                   cost="-" if r["cost"] is None else f"{r['cost']:.2f}",
                   turns="-" if r["turns"] is None else r["turns"])
        lines.append("| {task} | {agent} | {mode} | {chk} | {cf} | {context_calls} | {history_calls} | "
                     "{work_files} | {described} | {outcomes} | {turns} | {cost} |".format(**row))

    groups = defaultdict(list)
    for r in runs:
        groups[(r["agent"], r["mode"])].append(r)
    lines += ["", "## Summary", "",
              "| Agent | Mode | Runs | Checks passed | Context first | Files described | Outcomes recorded | Total cost (USD) |",
              "| --- | --- | --- | --- | --- | --- | --- | --- |"]
    for (agent, mode), rs in sorted(groups.items()):
        wf = sum(r["work_files"] for r in rs)
        costs = [r["cost"] for r in rs if r["cost"] is not None]
        lines.append(f"| {agent} | {mode} | {len(rs)} | {pct(sum(r['pass'] for r in rs), len(rs))} | "
                     f"{pct(sum(r['context_first'] for r in rs), len(rs))} | "
                     f"{pct(sum(r['described'] for r in rs), wf)} | {sum(r['outcomes'] for r in rs)} | "
                     f"{f'{sum(costs):.2f}' if costs else '-'} |")
    with open(os.path.join(out, "results.md"), "w", encoding="utf-8") as f:
        f.write("\n".join(lines) + "\n")

    rl = ["# Recorded reasons", "", "Grade each 1-5 with the rubric in bench/skill/README.md.", ""]
    for r in runs:
        for path, summary, reason in r["reasons"]:
            rl += [f"## {r['task']} / {r['agent']}-{r['mode']} / {path}", "",
                   f"- summary: {summary}", f"- reason: {reason or '(none)'}", "- grade: ", ""]
    with open(os.path.join(out, "reasons.md"), "w", encoding="utf-8") as f:
        f.write("\n".join(rl))
    print(f"{len(runs)} run(s): {os.path.join(out, 'results.md')}, {os.path.join(out, 'reasons.md')}")


if __name__ == "__main__":
    main()
