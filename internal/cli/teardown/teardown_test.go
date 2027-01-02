package teardown

import (
	"testing"

	"github.com/cjrdz/githints/internal/cli/initialize"
	"github.com/cjrdz/githints/internal/clitest"
	"github.com/cjrdz/githints/internal/gitutil"
)

// initManagedHooks installs githints hooks in the current temp repo and
// returns the hooks directory.
func initManagedHooks(t *testing.T, dir string) string {
	t.Helper()
	t.Setenv("GITHINTS_SALT_DIR", t.TempDir())
	if err := initialize.Init(nil); err != nil {
		t.Fatalf("initialize.Init: %v", err)
	}
	hooksDir, err := gitutil.HooksDir(dir)
	if err != nil {
		t.Fatalf("HooksDir: %v", err)
	}
	return hooksDir
}

// uninstall removes the anchors and the scratch copy of a remote's that a
// refused `anchors push` leaves; -dry-run removes neither.
func TestRemoveAnchorsTakesTheScratchRefToo(t *testing.T) {
	dir := clitest.ChdirTempRepo(t)
	clitest.RunGit(t, dir, "commit", "-q", "--allow-empty", "-m", "c")
	for _, ref := range []string{gitutil.AnchorsRef, gitutil.RemoteAnchorsRef} {
		clitest.RunGit(t, dir, "notes", "--ref="+ref, "add", "-m", "n", "HEAD")
	}
	if changed, err := removeAnchors(true); err != nil || !changed {
		t.Fatalf("dry run: changed=%v err=%v", changed, err)
	}
	for _, ref := range []string{gitutil.AnchorsRef, gitutil.RemoteAnchorsRef} {
		if !gitutil.RefExists(ref) {
			t.Errorf("dry run removed %s", ref)
		}
	}
	if changed, err := removeAnchors(false); err != nil || !changed {
		t.Fatalf("remove: changed=%v err=%v", changed, err)
	}
	for _, ref := range []string{gitutil.AnchorsRef, gitutil.RemoteAnchorsRef} {
		if gitutil.RefExists(ref) {
			t.Errorf("%s survived uninstall", ref)
		}
	}
	if changed, err := removeAnchors(false); err != nil || changed {
		t.Errorf("second remove: changed=%v err=%v", changed, err)
	}
}
