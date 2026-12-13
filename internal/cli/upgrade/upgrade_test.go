package upgrade

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cjrdz/githints/internal/cli/core"
	"github.com/cjrdz/githints/internal/cli/doctor"
	"github.com/cjrdz/githints/internal/cli/initialize"
	"github.com/cjrdz/githints/internal/clitest"
	"github.com/cjrdz/githints/internal/index"
	"github.com/cjrdz/githints/internal/index/lang"
	"github.com/cjrdz/githints/internal/managed"
	"github.com/cjrdz/githints/skills"
)

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
}

// A repository set up by an older githints: hooks naming a binary that moved,
// a managed block with old text, and a .gitignore whose block was lost.
func TestUpgradeRefreshesAStaleRepository(t *testing.T) {
	t.Setenv("GITHINTS_SALT_DIR", t.TempDir())
	dir := clitest.ChdirTempRepo(t)
	if err := initialize.Init(nil); err != nil {
		t.Fatal(err)
	}
	exe, err := managed.RunningBinary()
	if err != nil {
		t.Fatal(err)
	}
	postCommit := filepath.Join(dir, ".git", "hooks", "post-commit")
	agents := filepath.Join(dir, "AGENTS.md")
	gitignore := filepath.Join(dir, ".gitignore")

	// An older install that still exists: the hook runs it, not this binary.
	// (A path that is gone fails doctor outright unless githints is on PATH.)
	oldBinary := filepath.Join(t.TempDir(), "githints")
	write(t, oldBinary, "#!/bin/sh\n")
	staleHook := managed.HookScriptFor(oldBinary, "hook-run")
	write(t, postCommit, staleHook)
	staleAgents := strings.Replace(read(t, agents), "## Change tracking with githints", "## Change tracking (old text)", 1)
	write(t, agents, staleAgents)
	write(t, gitignore, "node_modules/\n")

	out, err := clitest.CaptureStdout(t, func() error { return Run([]string{"-dry-run"}, "9.9.9") })
	if err != nil {
		t.Fatalf("dry run: %v\n%s", err, out)
	}
	for _, want := range []string{"would repoint the post-commit hook", "would refresh the githints block in AGENTS.md", "would refresh the githints block in .gitignore"} {
		if !strings.Contains(out, want) {
			t.Errorf("dry run output lacks %q:\n%s", want, out)
		}
	}
	if read(t, postCommit) != staleHook || read(t, agents) != staleAgents || read(t, gitignore) != "node_modules/\n" {
		t.Fatal("-dry-run changed files")
	}
	if strings.Contains(out, "restart your MCP servers") {
		t.Errorf("dry run asked for a restart:\n%s", out)
	}

	out, err = clitest.CaptureStdout(t, func() error { return Run(nil, "9.9.9") })
	if err != nil {
		t.Fatalf("upgrade: %v\n%s", err, out)
	}
	if got := read(t, postCommit); got != managed.HookScriptFor(exe, "hook-run") {
		t.Errorf("post-commit not repointed:\n%s", got)
	}
	if strings.Contains(read(t, agents), "(old text)") {
		t.Error("AGENTS.md block not refreshed")
	}
	if got := read(t, gitignore); !strings.HasPrefix(got, "node_modules/\n") || !strings.Contains(got, ".githints/") {
		t.Errorf(".gitignore: %q", got)
	}
	if !strings.Contains(out, "restart your MCP servers") || !strings.Contains(out, "already current:") || !strings.Contains(out, "pre-commit hook") {
		t.Errorf("upgrade output:\n%s", out)
	}

	out, err = clitest.CaptureStdout(t, func() error { return Run(nil, "9.9.9") })
	if err != nil {
		t.Fatalf("second upgrade: %v\n%s", err, out)
	}
	if !strings.Contains(out, "everything githints manages here is current") || strings.Contains(out, "restart your MCP servers") {
		t.Errorf("a second run should change nothing:\n%s", out)
	}
}

// Hand-written instructions and someone else's hook are not githints' to
// rewrite.
func TestUpgradeLeavesForeignFilesAlone(t *testing.T) {
	t.Setenv("GITHINTS_SALT_DIR", t.TempDir())
	dir := clitest.ChdirTempRepo(t)
	if err := initialize.Init(nil); err != nil {
		t.Fatal(err)
	}
	agents := filepath.Join(dir, "AGENTS.md")
	preCommit := filepath.Join(dir, ".git", "hooks", "pre-commit")
	write(t, agents, "# Our own rules\n")
	write(t, preCommit, "#!/bin/sh\nexit 0\n")

	out, err := clitest.CaptureStdout(t, func() error { return Run(nil, "9.9.9") })
	if err != nil {
		t.Fatalf("upgrade: %v\n%s", err, out)
	}
	if read(t, agents) != "# Our own rules\n" || read(t, preCommit) != "#!/bin/sh\nexit 0\n" {
		t.Error("upgrade rewrote a file githints does not manage")
	}
	for _, want := range []string{"AGENTS.md has no githints block; left alone", "pre-commit hook was not installed by githints; left alone"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

// An index written by another schema version: a dry run says it would rebuild
// it and leaves every row in place. It used to open the index read-write,
// which reset it on the spot, as doctor (run by the dry run) also did.
func TestDryRunLeavesAnOldSchemaIndexAlone(t *testing.T) {
	t.Setenv("GITHINTS_SALT_DIR", t.TempDir())
	dir := clitest.ChdirTempRepo(t)
	if err := initialize.Init(nil); err != nil {
		t.Fatal(err)
	}
	path := lang.IndexDBPath(dir)
	s, err := index.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	exec := func(q string) {
		t.Helper()
		db, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO symbols (name, kind, file_path, line_start, line_end) VALUES ('Keep', 'func', 'a.go', 1, 2)`)
	exec(`UPDATE meta SET value = '1' WHERE key = 'schema_version'`)

	out, err := clitest.CaptureStdout(t, func() error { return Run([]string{"-dry-run"}, "9.9.9") })
	if err != nil {
		t.Logf("dry run: %v", err) // doctor may warn about other things here
	}
	if !strings.Contains(out, "would rebuild the index: it was written in index schema 1") {
		t.Errorf("dry run output lacks the schema reason:\n%s", out)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	var version string
	if err := db.QueryRow(`SELECT COUNT(*) FROM symbols`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT value FROM meta WHERE key = 'schema_version'`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if n != 1 || version != "1" {
		t.Errorf("after the dry run: %d symbols, schema %q; want the old index untouched", n, version)
	}
}

// The restart message is for a binary change, which a fresh init by the same
// binary is not. It used to appear on the first upgrade of every repository.
func TestRestartMessageOnlyWhenTheBinaryChanged(t *testing.T) {
	t.Setenv("GITHINTS_SALT_DIR", t.TempDir())
	clitest.ChdirTempRepo(t)
	old := core.Version
	t.Cleanup(func() { core.Version = old })

	core.Version = "9.9.9"
	if err := initialize.Init(nil); err != nil {
		t.Fatal(err)
	}
	upgrade := func(version string) string {
		t.Helper()
		out, err := clitest.CaptureStdout(t, func() error { return Run(nil, version) })
		if err != nil {
			t.Logf("upgrade %s: %v", version, err) // doctor may warn here; the message is what matters
		}
		return out
	}
	if out := upgrade("9.9.9"); strings.Contains(out, "restart your MCP servers") {
		t.Errorf("first upgrade by the binary that ran init asked for a restart:\n%s", out)
	}
	if out := upgrade("9.9.10"); !strings.Contains(out, "githints 9.9.10 now manages this repository: restart your MCP servers") {
		t.Errorf("a newer binary did not ask for a restart:\n%s", out)
	}
	if out := upgrade("9.9.10"); strings.Contains(out, "restart your MCP servers") {
		t.Errorf("a second upgrade by the same binary asked again:\n%s", out)
	}

	// Re-running init with a newer binary keeps the stamp, so upgrade still
	// says the servers may be on an older binary.
	core.Version = "9.9.11"
	if err := initialize.Init(nil); err != nil {
		t.Fatal(err)
	}
	if out := upgrade("9.9.11"); !strings.Contains(out, "restart your MCP servers") {
		t.Errorf("init by a newer binary hid the restart:\n%s", out)
	}
}

// Hooks in a committed directory (core.hooksPath inside the repository) were
// written there only with init -force; upgrade must not commit this machine's
// binary path into them, as init refuses to without -force.
func TestUpgradeLeavesCommittedHooksAlone(t *testing.T) {
	t.Setenv("GITHINTS_SALT_DIR", t.TempDir())
	dir := clitest.ChdirTempRepo(t)
	clitest.RunGit(t, dir, "config", "core.hooksPath", ".husky")
	if err := initialize.Init([]string{"-force"}); err != nil {
		t.Fatal(err)
	}
	hook := filepath.Join(dir, ".husky", "post-commit")
	stale := managed.HookScriptFor(filepath.Join(t.TempDir(), "old-githints"), "hook-run")
	write(t, hook, stale)

	out, err := clitest.CaptureStdout(t, func() error { return Run(nil, "9.9.9") })
	if err != nil {
		t.Logf("upgrade: %v", err) // doctor may warn about the stale hook
	}
	if read(t, hook) != stale {
		t.Error("upgrade rewrote a hook in a committed hooks directory")
	}
	if !strings.Contains(out, "git runs them from .husky, inside the repository; left alone") {
		t.Errorf("output does not say why the hooks were skipped:\n%s", out)
	}
}

// upgrade refreshes a skill copy an older githints wrote, as it does a
// managed block, and leaves a SKILL.md githints did not write alone; doctor
// warns about the stale copy before and is quiet after.
func TestUpgradeRefreshesTheSkill(t *testing.T) {
	t.Setenv("GITHINTS_SALT_DIR", t.TempDir())
	dir := clitest.ChdirTempRepo(t)
	if err := initialize.Init(nil); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(dir, ".claude", "skills", "githints", "SKILL.md")
	foreign := filepath.Join(dir, ".agents", "skills", "githints", "SKILL.md")
	for _, p := range []string{stale, foreign} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	const old = "---\nname: githints\ndescription: an older copy\n---\n\nold\n"
	write(t, stale, old)
	write(t, foreign, "my own skill\n")

	if out, _ := clitest.CaptureStdout(t, doctor.Run); !strings.Contains(out, ".claude/skills/githints/SKILL.md differs") {
		t.Errorf("doctor did not report the stale skill:\n%s", out)
	}
	out, err := clitest.CaptureStdout(t, func() error { return Run([]string{"-dry-run"}, "9.9.9") })
	if err != nil {
		t.Fatalf("dry run: %v\n%s", err, out)
	}
	if !strings.Contains(out, "would refresh the githints skill in .claude/skills/githints/SKILL.md") || read(t, stale) != old {
		t.Errorf("dry run: wrong report or wrote the file:\n%s", out)
	}
	out, err = clitest.CaptureStdout(t, func() error { return Run(nil, "9.9.9") })
	if err != nil {
		t.Fatalf("upgrade: %v\n%s", err, out)
	}
	if read(t, stale) != string(skills.Githints) {
		t.Error("stale skill not refreshed")
	}
	if read(t, foreign) != "my own skill\n" || !strings.Contains(out, ".agents/skills/githints/SKILL.md is not githints' skill; left alone") {
		t.Errorf("foreign skill touched or not reported:\n%s", out)
	}
	if out, _ := clitest.CaptureStdout(t, doctor.Run); strings.Contains(out, "SKILL.md differs") {
		t.Errorf("doctor still reports the skill after upgrade:\n%s", out)
	}
}
