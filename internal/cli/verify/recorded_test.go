package verify

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cjrdz/githints/internal/cli/core"
	"github.com/cjrdz/githints/internal/cli/hooks"
	"github.com/cjrdz/githints/internal/cli/initialize"
	"github.com/cjrdz/githints/internal/cli/record"
	"github.com/cjrdz/githints/internal/clitest"
	"github.com/cjrdz/githints/internal/gitutil"
)

// TestRequireRecorded drives -require-recorded through the kinds of commit it
// must tell apart: one an agent described, one only the hook noticed, an
// amend of a described commit (matched by patch-id), a bot's commit, and a
// range that tries to be a git option.
func TestRequireRecorded(t *testing.T) {
	t.Setenv("GITHINTS_SALT_DIR", t.TempDir())
	dir := clitest.ChdirTempRepo(t)
	if err := initialize.Init(nil); err != nil {
		t.Fatalf("Init: %v", err)
	}
	clitest.RunGit(t, dir, "-c", "core.hooksPath="+os.DevNull, "commit", "-q", "--allow-empty", "-m", "base")
	base, err := gitutil.LastCommitHash()
	if err != nil {
		t.Fatal(err)
	}

	// The hooks init installed would run the test binary, so each commit
	// bypasses them and HookRun is called directly instead.
	commit := func(file, msg string, describe bool, extra ...string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, file), []byte("package a // "+msg+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if describe {
			if err := record.Record([]string{"-file=" + file, "-summary=add " + file + " for " + msg, "-reason=test"}); err != nil {
				t.Fatalf("Record: %v", err)
			}
		}
		clitest.RunGit(t, dir, "add", file)
		clitest.RunGit(t, dir, append([]string{"-c", "core.hooksPath=" + os.DevNull, "commit", "-q", "-m", msg}, extra...)...)
		if err := hooks.HookRun(); err != nil {
			t.Fatalf("HookRun: %v", err)
		}
	}
	verify := func(rng string) (string, error) {
		t.Helper()
		return clitest.CaptureStdout(t, func() error { return Run([]string{"-require-recorded=" + rng}) })
	}

	commit("a.go", "described", true)
	out, err := verify(base + "..HEAD")
	if err != nil || !strings.Contains(out, "recorded commits: OK (1 in") {
		t.Fatalf("one described commit: err %v, output:\n%s", err, out)
	}

	// Amending only the message changes the hash; the agent's row stays with
	// the old one, and the patch-id ties them together.
	clitest.RunGit(t, dir, "-c", "core.hooksPath="+os.DevNull, "commit", "-q", "--amend", "-m", "described, reworded")
	if err := hooks.HookRun(); err != nil {
		t.Fatalf("HookRun after amend: %v", err)
	}
	out, err = verify(base + "..HEAD")
	if err != nil || !strings.Contains(out, "1 matched to the commit they were rewritten from") {
		t.Fatalf("amended commit: err %v, output:\n%s", err, out)
	}

	// A bot's commit carries no rows and is skipped.
	commit("bot.go", "bump deps", false, "--author=dependabot[bot] <49699333+dependabot[bot]@users.noreply.github.com>")
	out, err = verify(base + "..HEAD")
	if err != nil || !strings.Contains(out, "1 bot commit(s) skipped") {
		t.Fatalf("bot commit: err %v, output:\n%s", err, out)
	}

	commit("b.go", "undescribed", false)
	out, err = verify(base + "..HEAD")
	if !errors.Is(err, core.ErrVerifyFailed) {
		t.Fatalf("hook-only commit: err = %v, want ErrVerifyFailed; output:\n%s", err, out)
	}
	if !strings.Contains(out, "recorded commits: 1 of 2 in") || !strings.Contains(out, "undescribed: only the commit hook noticed it (1 file(s))") {
		t.Fatalf("hook-only commit not reported:\n%s", out)
	}
	// Without the flag the same log verifies: the check is opt-in.
	if _, err := clitest.CaptureStdout(t, func() error { return Run(nil) }); err != nil {
		t.Fatalf("verify without -require-recorded: %v", err)
	}

	for _, bad := range []string{"--output=x", "HEAD..--all", "HEAD ..x", "a\nb"} {
		_, err := verify(bad)
		if err == nil || errors.Is(err, core.ErrVerifyFailed) || !strings.Contains(err.Error(), "invalid revision range") {
			t.Errorf("range %q: err = %v, want an invalid-range error", bad, err)
		}
	}
}
