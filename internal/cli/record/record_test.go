package record

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cjrdz/githints/internal/cli/initialize"
	"github.com/cjrdz/githints/internal/clitest"
	"github.com/cjrdz/githints/internal/store"
)

func TestRenderCommand(t *testing.T) {
	t.Setenv("GITHINTS_SALT_DIR", t.TempDir())
	dir := clitest.ChdirTempRepo(t)

	if err := initialize.Init([]string{}); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if err := Record([]string{"-file=main.go", "-summary=add main"}); err != nil {
		t.Fatalf("Record: %v", err)
	}

	changesPath := filepath.Join(dir, ".githints", "CHANGES.md")
	if _, err := os.Stat(changesPath); err != nil {
		t.Fatalf("CHANGES.md not rendered after record: %v", err)
	}
	if err := os.Remove(changesPath); err != nil {
		t.Fatalf("remove CHANGES.md: %v", err)
	}

	// Calling Render directly now exercises the exported command. The command
	// table coverage lives in the parent cli package tests.
	if err := Render(); err != nil {
		t.Fatalf("render: %v", err)
	}
	if _, err := os.Stat(changesPath); err != nil {
		t.Fatalf("CHANGES.md not rendered after render command: %v", err)
	}
}

// One hint that cannot be written must not stop the rest or CHANGES.md. The
// hint for a.go is the file .githints/a.go.md, so the one for a.go.md/x
// cannot make its directory there, on every OS (or, rendered first, a.go's
// hint finds a directory in its place).
func TestRenderKeepsGoingPastAFailedHint(t *testing.T) {
	t.Setenv("GITHINTS_SALT_DIR", t.TempDir())
	dir := clitest.ChdirTempRepo(t)
	if err := initialize.InitQuiet(nil); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(dir, ".githints", "store.db"))
	if err != nil {
		t.Fatal(err)
	}
	for i, f := range []string{"a.go", "a.go.md/x", "z.go"} {
		if _, err := st.Insert(store.Change{FilePath: f, Source: "agent", Summary: "s", RecordedAt: int64(1_700_000_000 + i)}); err != nil {
			t.Fatal(err)
		}
	}
	st.Close()

	errOut, _ := clitest.CaptureStderr(t, func() error {
		_, err = clitest.CaptureStdout(t, Render)
		return nil
	})
	if err == nil || !strings.Contains(errOut, "could not write the hint") {
		t.Errorf("render = %v, stderr %q; want the failed hint reported", err, errOut)
	}
	for _, f := range []string{"CHANGES.md", "z.go.md"} {
		if _, err := os.Stat(filepath.Join(dir, ".githints", f)); err != nil {
			t.Errorf("%s not rendered after a failed hint: %v", f, err)
		}
	}
}

// TestUsageMatchesCommandTable enforces that every command advertised in
// usageText is dispatchable and every dispatchable command is advertised.
// `githints render` shipped broken because usage() promised a command the
// dispatch switch never handled.
