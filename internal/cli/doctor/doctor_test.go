package doctor

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/cjrdz/githints/internal/cli/initialize"
	"github.com/cjrdz/githints/internal/cli/mcpcfg"
	"github.com/cjrdz/githints/internal/clitest"
	"github.com/cjrdz/githints/internal/index"
	"github.com/cjrdz/githints/internal/index/lang"
	"github.com/cjrdz/githints/internal/integrity"
	"github.com/cjrdz/githints/internal/managed"
	"github.com/cjrdz/githints/internal/recorder"
	"github.com/cjrdz/githints/internal/store"
)

func doctorLevels(results []Result) map[string]Level {
	worst := map[string]Level{}
	for _, r := range results {
		if r.Level > worst[r.Name] {
			worst[r.Name] = r.Level
		}
	}
	return worst
}

func TestDoctorBeforeInit(t *testing.T) {
	t.Setenv("GITHINTS_SALT_DIR", t.TempDir())
	clitest.ChdirTempRepo(t)
	if got := doctorLevels(runChecks()); got["init"] != LevelFail {
		t.Fatalf("doctor before init: %v", got)
	}
}

func TestDoctorHealthyRepo(t *testing.T) {
	t.Setenv("GITHINTS_SALT_DIR", t.TempDir())
	dir := clitest.ChdirTempRepo(t)
	if err := initialize.Init(nil); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(dir, ".githints", "store.db"))
	if err != nil {
		t.Fatal(err)
	}
	key, err := integrity.KeyFromRepo(dir)
	if err != nil {
		st.Close()
		t.Fatal(err)
	}
	if err := recorder.Record(st, dir, key, recorder.Input{FilePath: "a.go", Summary: "x", Source: "agent"}); err != nil {
		st.Close()
		t.Fatal(err)
	}
	st.Close()
	for name, level := range doctorLevels(runChecks()) {
		if level == LevelFail {
			t.Errorf("%s failed on a freshly initialized repo", name)
		}
	}

	// A hook that lost its execute bit is skipped by git without a word.
	hook := filepath.Join(dir, ".git", "hooks", "post-commit")
	if err := os.Chmod(hook, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := doctorLevels(runChecks()); got["hooks"] != LevelFail && runtime.GOOS != "windows" {
		t.Errorf("non-executable hook not reported: %v", got)
	}
}

func TestDoctorPointsStaleSetupAtUpgrade(t *testing.T) {
	t.Setenv("GITHINTS_SALT_DIR", t.TempDir())
	dir := clitest.ChdirTempRepo(t)
	if err := initialize.Init(nil); err != nil {
		t.Fatal(err)
	}
	if got := doctorLevels(runChecks()); got["hooks"] != LevelOK || got["blocks"] != LevelOK {
		t.Fatalf("fresh init: %v", got)
	}

	other := filepath.Join(t.TempDir(), "githints")
	if err := os.WriteFile(other, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	hook := filepath.Join(dir, ".git", "hooks", "post-commit")
	if err := os.WriteFile(hook, []byte(managed.HookScriptFor(other, "hook-run")), 0o755); err != nil {
		t.Fatal(err)
	}
	agents := filepath.Join(dir, "AGENTS.md")
	data, err := os.ReadFile(agents)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(agents, []byte(strings.Replace(string(data), "## Change tracking with githints", "## Change tracking (old text)", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("build/\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var details []string
	for _, r := range runChecks() {
		if r.Level == LevelWarn && (r.Name == "hooks" || r.Name == "blocks") {
			if r.Fix != "githints upgrade" && r.Fix != "githints upgrade (repoints the hooks)" {
				t.Errorf("%s warning %q points at %q, not githints upgrade", r.Name, r.Detail, r.Fix)
			}
			details = append(details, r.Detail)
		}
	}
	joined := strings.Join(details, "\n")
	for _, want := range []string{"post-commit runs " + filepath.ToSlash(other), "block in AGENTS.md differs", ".gitignore has no githints block"} {
		if !strings.Contains(joined, want) {
			t.Errorf("no warning containing %q in:\n%s", want, joined)
		}
	}
}

// Only a full scan stamps the resolver version, so an index the hook alone
// built reads 0; that is "never fully built", not "an older githints".
func TestIndexBuiltOnlyByCommitsIsNotCalledOld(t *testing.T) {
	dir := t.TempDir()
	if got := IndexRebuildReason(dir, []string{"auto"}); got != "" {
		t.Errorf("no index: %q", got)
	}
	if _, err := os.Stat(lang.IndexDBPath(dir)); err == nil {
		t.Error("IndexRebuildReason created index.db")
	}
	db, err := index.Open(lang.IndexDBPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	if got := IndexRebuildReason(dir, []string{"auto"}); !strings.Contains(got, "never a full scan") || strings.Contains(got, "older") {
		t.Errorf("reason = %q", got)
	}
}

// doctor is a diagnostic: it must not create a salt as a side effect.
func TestDoctorIsReadOnly(t *testing.T) {
	saltDir := t.TempDir()
	t.Setenv("GITHINTS_SALT_DIR", saltDir)
	clitest.ChdirTempRepo(t)
	if err := initialize.Init(nil); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(saltDir)
	for _, e := range entries {
		if err := os.Remove(filepath.Join(saltDir, e.Name())); err != nil {
			t.Fatal(err)
		}
	}
	runChecks()
	if entries, _ := os.ReadDir(saltDir); len(entries) != 0 {
		t.Fatalf("doctor created %d salt file(s)", len(entries))
	}
}

// A config's command that cannot start this githints is a warning naming the
// file and `githints setup -update`; one that runs this binary is fine.
func TestCheckMCPCommand(t *testing.T) {
	root := t.TempDir()
	cfg := filepath.Join(root, ".mcp.json")
	bins := t.TempDir()
	running := filepath.Join(bins, "githints-now")
	other := filepath.Join(bins, "githints-old")
	for _, p := range []string{running, other} {
		if err := os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	check := func(cmd string) (Result, bool) {
		return checkMCPCommand(root, mcpcfg.ConfiguredCommand{Path: cfg, Command: cmd}, running)
	}
	if r, bad := check(filepath.Join(bins, "gone")); !bad || !strings.Contains(r.Detail, "which is gone") || !strings.Contains(r.Fix, "githints setup -update") {
		t.Errorf("gone: %+v %v", r, bad)
	}
	if r, bad := check(other); !bad || !strings.Contains(r.Detail, "not this githints") {
		t.Errorf("another binary: %+v %v", r, bad)
	}
	if r, bad := check(running); bad {
		t.Errorf("this binary: %+v", r)
	}
	t.Setenv("PATH", t.TempDir())
	if r, bad := check("githints"); !bad || !strings.Contains(r.Detail, "none on PATH") {
		t.Errorf("bare githints, none on PATH: %+v %v", r, bad)
	}
}

// Through checkMCP: a project config whose absolute command is gone warns.
func TestCheckMCPReadsTheConfigsCommand(t *testing.T) {
	root := t.TempDir()
	gone := filepath.Join(t.TempDir(), "githints")
	data := `{"mcpServers":{"githints":{"type":"stdio","command":` + strconv.Quote(gone) + `,"args":["serve"]}}}`
	if err := os.WriteFile(filepath.Join(root, ".mcp.json"), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	var warned bool
	for _, r := range checkMCP(root) {
		if r.Level == LevelWarn && strings.Contains(r.Detail, ".mcp.json runs "+gone+", which is gone") {
			warned = true
		}
	}
	if !warned {
		t.Errorf("no warning for a gone command: %+v", checkMCP(root))
	}
}

// The Claude Code plugin enabled in the project's settings registers the
// server; with a githints .mcp.json beside it, Claude Code would run two.
func TestCheckMCPSeesThePlugin(t *testing.T) {
	root := t.TempDir()
	write := func(rel, data string) {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	has := func(rs []Result, level Level, text string) bool {
		for _, r := range rs {
			if r.Level == level && strings.Contains(r.Detail, text) {
				return true
			}
		}
		return false
	}

	write(".claude/settings.json", `{"enabledPlugins":{"githints@githints":false,"other@x":true}}`)
	if rs := checkMCP(root); !has(rs, LevelWarn, "no project MCP config") {
		t.Errorf("a disabled plugin counted: %+v", rs)
	}
	write(".claude/settings.json", `not json`)
	if rs := checkMCP(root); !has(rs, LevelWarn, "no project MCP config") {
		t.Errorf("unparsable settings counted: %+v", rs)
	}

	write(".claude/settings.json", `{"enabledPlugins":{"githints@githints":true}}`)
	rs := checkMCP(root)
	if !has(rs, LevelOK, "the Claude Code plugin (.claude/settings.json)") || has(rs, LevelWarn, "twice") {
		t.Errorf("plugin alone: %+v", rs)
	}
	write(".mcp.json", `{"mcpServers":{"githints":{"command":"githints","args":["serve"]}}}`)
	if rs := checkMCP(root); !has(rs, LevelWarn, "starts githints twice") {
		t.Errorf("plugin and .mcp.json: %+v", rs)
	}
	t.Setenv("PATH", t.TempDir())
	if rs := checkMCP(root); !has(rs, LevelWarn, "plugin runs githints from PATH, and there is none") {
		t.Errorf("no githints on PATH: %+v", rs)
	}
}

func TestRecordingDetail(t *testing.T) {
	if got := recordingDetail(store.Coverage{}); got != "no recorded commits yet" {
		t.Errorf("empty: %q", got)
	}

	got := recordingDetail(store.Coverage{Commits: 3, Files: 4, Described: 3, ByAgent: []store.AgentCount{
		{Agent: "client:opencode", Files: 2}, {Agent: "evil\x1b[31mred\x1b[0m", Files: 1},
	}})
	want := "last 3 commit(s): 3 of 4 changed file(s) described by an agent (75%), 1 by the hook only; client:opencode 2, evil"
	if !strings.HasPrefix(got, want) {
		t.Errorf("got  %q\nwant prefix %q", got, want)
	}
	// Agent names are recorded text: no escape byte may reach the terminal.
	if strings.ContainsRune(got, '\x1b') {
		t.Errorf("escape sequence printed: %q", got)
	}

	var many []store.AgentCount
	for _, n := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		many = append(many, store.AgentCount{Agent: n, Files: 1})
	}
	got = recordingDetail(store.Coverage{Commits: 7, Files: 7, Described: 7, ByAgent: many})
	if !strings.HasSuffix(got, "; a 1, b 1, c 1, d 1, e 1, 2 other(s) 2") || strings.Contains(got, "hook only") {
		t.Errorf("capped list: %q", got)
	}
}
