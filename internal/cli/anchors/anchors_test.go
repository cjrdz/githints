package anchors

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cjrdz/githints/internal/cli/doctor"
	"github.com/cjrdz/githints/internal/cli/hooks"
	"github.com/cjrdz/githints/internal/cli/initialize"
	"github.com/cjrdz/githints/internal/clitest"
	"github.com/cjrdz/githints/internal/gitutil"
)

// repoWithAnchor is an initialized repository with one anchored commit and a
// bare repository as its origin.
func repoWithAnchor(t *testing.T) (dir, bare string) {
	t.Helper()
	t.Setenv("GITHINTS_SALT_DIR", t.TempDir())
	bare = t.TempDir()
	if out, err := exec.Command("git", "init", "-q", "--bare", bare).CombinedOutput(); err != nil {
		t.Fatalf("git init --bare: %v\n%s", err, out)
	}
	dir = clitest.ChdirTempRepo(t)
	if err := initialize.Init(nil); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"post-commit", "pre-commit"} {
		_ = os.Remove(filepath.Join(dir, ".git", "hooks", name)) // run by hand below
	}
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	clitest.RunGit(t, dir, "add", "a.go")
	clitest.RunGit(t, dir, "commit", "-m", "first")
	if err := hooks.HookRun(); err != nil {
		t.Fatal(err)
	}
	clitest.RunGit(t, dir, "remote", "add", "origin", bare)
	return dir, bare
}

func remoteAnchors(t *testing.T, bare string) string {
	t.Helper()
	out, _ := exec.Command("git", "-C", bare, "rev-parse", "--verify", "--quiet", gitutil.AnchorsRef).Output()
	return strings.TrimSpace(string(out))
}

func TestPushAndFetchAnchors(t *testing.T) {
	dir, bare := repoWithAnchor(t)
	local := gitutil.RefHash(gitutil.AnchorsRef)
	if local == "" {
		t.Fatal("the hook wrote no anchor")
	}
	out, _ := clitest.CaptureStdout(t, func() error { return doctor.Run() })
	if !strings.Contains(out, "exist only on this machine") {
		t.Errorf("doctor did not warn about unpushed anchors:\n%s", out)
	}

	if err := Run([]string{"push"}); err != nil {
		t.Fatalf("push: %v", err)
	}
	if got := remoteAnchors(t, bare); got != local {
		t.Fatalf("remote anchors = %q, want %s", got, local)
	}
	out, _ = clitest.CaptureStdout(t, func() error { return doctor.Run() })
	if strings.Contains(out, "exist only on this machine") {
		t.Errorf("doctor still warns after a push:\n%s", out)
	}

	// A second clone of the store's repository fetches them.
	clitest.RunGit(t, dir, "update-ref", "-d", gitutil.AnchorsRef)
	if err := Run([]string{"fetch", "origin"}); err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if got := gitutil.RefHash(gitutil.AnchorsRef); got != local {
		t.Errorf("fetched anchors = %q, want %s", got, local)
	}
}

// The remote lands in argv, so only a configured remote name is accepted.
func TestAnchorsRefusesAnythingButARemoteName(t *testing.T) {
	_, bare := repoWithAnchor(t)
	for _, remote := range []string{"--upload-pack=touch /tmp/x", "-v", bare, "nosuchremote"} {
		if err := Run([]string{"push", remote}); err == nil {
			t.Errorf("push to %q was attempted", remote)
		}
		if err := Run([]string{"fetch", remote}); err == nil {
			t.Errorf("fetch from %q was attempted", remote)
		}
	}
	if err := Run([]string{"pull"}); err == nil {
		t.Error("an unknown subcommand was accepted")
	}
}

// commitAndAnchor makes a commit and runs the post-commit hook by hand, so the
// local anchors gain one note.
func commitAndAnchor(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("package a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	clitest.RunGit(t, dir, "add", name)
	clitest.RunGit(t, dir, "commit", "-m", "add "+name)
	if err := hooks.HookRun(); err != nil {
		t.Fatal(err)
	}
}

func pushErr(t *testing.T) string {
	t.Helper()
	err := Run([]string{"push"})
	if err == nil {
		t.Fatal("the push was not refused")
	}
	return err.Error()
}

// The remote moved on and this clone did not: fetch, then push.
func TestRejectedPushWhenTheRemoteIsAhead(t *testing.T) {
	dir, bare := repoWithAnchor(t)
	first := gitutil.RefHash(gitutil.AnchorsRef)
	commitAndAnchor(t, dir, "b.go")
	if err := Run([]string{"push"}); err != nil {
		t.Fatal(err)
	}
	clitest.RunGit(t, dir, "update-ref", gitutil.AnchorsRef, first) // this clone falls behind

	msg := pushErr(t)
	if !strings.Contains(msg, "origin has anchors this clone lacks: run `githints anchors fetch origin`, then push again") {
		t.Fatalf("no fetch guidance:\n%s", msg)
	}
	if err := Run([]string{"fetch", "origin"}); err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if got, want := gitutil.RefHash(gitutil.AnchorsRef), remoteAnchors(t, bare); got != want {
		t.Errorf("after fetch local = %s, remote = %s", got, want)
	}
}

// Both sides have anchors on commits this repository has: merge them.
func TestRejectedPushWhenBothSidesHaveAnchors(t *testing.T) {
	dir, bare := repoWithAnchor(t)
	if err := Run([]string{"push"}); err != nil {
		t.Fatal(err)
	}
	pushed := gitutil.RefHash(gitutil.AnchorsRef)
	// The remote gains a note on a commit this clone has, written elsewhere.
	clitest.RunGit(t, dir, "commit", "--allow-empty", "-m", "unanchored")
	other := "refs/notes/other"
	clitest.RunGit(t, dir, "update-ref", other, pushed)
	clitest.RunGit(t, dir, "notes", "--ref="+other, "add", "-m", "written by another clone", "HEAD")
	clitest.RunGit(t, dir, "push", "-q", "origin", other+":"+gitutil.AnchorsRef)
	clitest.RunGit(t, dir, "update-ref", "-d", other)
	commitAndAnchor(t, dir, "b.go") // and this clone gains its own

	msg := pushErr(t)
	if !strings.Contains(msg, "both have anchors the other lacks") || !strings.Contains(msg, "git notes --ref=githints merge "+gitutil.RemoteAnchorsRef) {
		t.Fatalf("no merge guidance:\n%s", msg)
	}
	if strings.Contains(msg, "force") {
		t.Errorf("a force was suggested for anchors that can be merged:\n%s", msg)
	}
	clitest.RunGit(t, dir, "notes", "--ref=githints", "merge", gitutil.RemoteAnchorsRef)
	if err := Run([]string{"push"}); err != nil {
		t.Fatalf("push after the merge: %v", err)
	}
	if got, want := remoteAnchors(t, bare), gitutil.RefHash(gitutil.AnchorsRef); got != want {
		t.Errorf("remote = %s, local = %s", got, want)
	}
}

// The remote's anchors name only commits this repository does not have (a
// rewritten history, or another log): replace them, keeping a copy, and never
// force without a lease.
func TestRejectedPushWhenTheRemoteAnchorsAreOrphans(t *testing.T) {
	dir, bare := repoWithAnchor(t)
	elsewhere := t.TempDir()
	clitest.RunGit(t, elsewhere, "init", "-q")
	// CI has no git identity; a notes commit needs one as much as a commit.
	clitest.RunGit(t, elsewhere, "config", "user.name", "t")
	clitest.RunGit(t, elsewhere, "config", "user.email", "t@example.invalid")
	clitest.RunGit(t, elsewhere, "commit", "-q", "--allow-empty", "-m", "gone")
	clitest.RunGit(t, elsewhere, "notes", "--ref=githints", "add", "-m", "githints-root: 00", "HEAD")
	clitest.RunGit(t, elsewhere, "push", "-q", bare, gitutil.AnchorsRef+":"+gitutil.AnchorsRef)
	theirs := remoteAnchors(t, bare)

	msg := pushErr(t)
	if !strings.Contains(msg, "name only commits that are not in this repository") ||
		!strings.Contains(msg, "--force-with-lease="+gitutil.AnchorsRef+":"+theirs) ||
		!strings.Contains(msg, "refs/notes/githints-archive-"+theirs[:12]) {
		t.Fatalf("no replace guidance:\n%s", msg)
	}
	if remoteAnchors(t, bare) != theirs {
		t.Fatal("the remote's anchors changed without the person running anything")
	}
	clitest.RunGit(t, dir, "push", "-q", "origin", gitutil.RemoteAnchorsRef+":refs/notes/githints-archive-"+theirs[:12])
	clitest.RunGit(t, dir, "push", "-q", "--force-with-lease="+gitutil.AnchorsRef+":"+theirs, "origin", gitutil.AnchorsRef+":"+gitutil.AnchorsRef)
	if err := Run([]string{"push"}); err != nil {
		t.Fatalf("push after replacing: %v", err)
	}
	if got, want := remoteAnchors(t, bare), gitutil.RefHash(gitutil.AnchorsRef); got != want {
		t.Errorf("remote = %s, local = %s", got, want)
	}
	out, _ := exec.Command("git", "-C", bare, "rev-parse", "refs/notes/githints-archive-"+theirs[:12]).Output()
	if strings.TrimSpace(string(out)) != theirs {
		t.Error("the old anchors were not kept")
	}
}
