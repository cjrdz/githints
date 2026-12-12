package cli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cjrdz/githints/internal/cli/core"
	"github.com/cjrdz/githints/internal/cli/initialize"
	"github.com/cjrdz/githints/internal/clitest"
)

// TestHostileTextStaysDataInEveryCommand runs the injection corpus
// (clitest.Hostile) through the CLI: what a terminal prints, what an agent
// without MCP reads, and the markdown and HTML githints writes. Its MCP twin
// is TestHostileTextStaysDataInEveryTool.
func TestHostileTextStaysDataInEveryCommand(t *testing.T) {
	t.Setenv("GITHINTS_SALT_DIR", t.TempDir())
	dir := chdirTempRepo(t)
	if err := initialize.InitQuiet(nil); err != nil {
		t.Fatal(err)
	}
	clitest.PlantHostile(t, dir)

	const focus = "-focus=internal/store/user.go"
	for _, run := range []struct {
		args []string
		json bool
		// wantAnchor is false where recorded text is not part of the output
		// unless something is wrong (verify names rows by id).
		noAnchor bool
	}{
		{args: []string{"log", "-limit=500"}},
		{args: []string{"log", "-query=ANCHOR", "-limit=500"}},
		{args: []string{"log", "-file=" + clitest.HostileName(14)}},
		{args: []string{"brief"}},
		{args: []string{"index", "facets", "-facet=route", "-limit=500"}},
		{args: []string{"index", "status"}},
		{args: []string{"index", "graph", "-format=json", "-o=-", focus, "-depth=1"}, json: true},
		{args: []string{"index", "graph", "-format=mermaid", "-o=-", focus, "-depth=1"}},
		{args: []string{"index", "graph", "-format=dot", "-o=-", focus, "-depth=1"}},
		{args: []string{"index", "graph", "-format=html", "-o=-", focus, "-depth=1"}},
		{args: []string{"note", "list"}},
		{args: []string{"note", "search", "-query=ANCHOR"}},
		{args: []string{"note", "get", "hostile-0"}},
		{args: []string{"doctor"}},
		{args: []string{"verify"}, noAnchor: true},
	} {
		surface := "githints " + strings.Join(run.args, " ")
		cmd := commands[run.args[0]]
		var out string
		errOut, _ := clitest.CaptureStderr(t, func() error {
			var err error
			// The commands' own errors (verify fails on rows nobody signed)
			// are expected; only what they print is under test.
			out, err = clitest.CaptureStdout(t, func() error { return cmd(run.args[1:]) })
			_ = err
			return nil
		})
		clitest.CheckDisplay(t, surface+" (stderr)", errOut)
		switch {
		case run.json:
			clitest.CheckJSON(t, surface, out)
		case strings.Contains(surface, "html"):
			clitest.CheckHTML(t, surface, out, "graph-data")
		default:
			clitest.CheckDisplay(t, surface, out)
		}
		if !run.noAnchor && !strings.Contains(out, clitest.Anchor) {
			t.Errorf("%s: no recorded text in the output, so nothing was checked:\n%s%s", surface, out, errOut)
		}
	}

	// The markdown githints writes for people and agents to read: CHANGES.md
	// and the per-file hints, rendered from the store.
	renderErr, _ := clitest.CaptureStderr(t, func() error {
		_, err := clitest.CaptureStdout(t, func() error { return commands["render"](nil) })
		return err
	})
	// It names each path it refused, quoted.
	clitest.CheckDisplay(t, "githints render (stderr)", renderErr)
	ghDir := filepath.Join(dir, ".githints")
	pages := 0
	err := filepath.WalkDir(ghDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "notes" {
			return filepath.SkipDir // written by hand, by design
		}
		if d.IsDir() || filepath.Ext(path) != ".md" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path) // for the message only
		clitest.CheckMarkdown(t, rel, string(data))
		if strings.Contains(string(data), clitest.Anchor) {
			pages++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if pages == 0 {
		t.Error("render wrote no page holding recorded text, so nothing was checked")
	}

	// The notes viewer.
	if _, err := clitest.CaptureStdout(t, func() error { return commands["note"]([]string{"render"}) }); err != nil {
		t.Fatalf("note render: %v", err)
	}
	page, err := os.ReadFile(filepath.Join(ghDir, "notes.html"))
	if err != nil {
		t.Fatal(err)
	}
	clitest.CheckHTML(t, "notes.html", string(page), "notes-data")
	if !strings.Contains(string(page), clitest.Anchor) {
		t.Error("notes.html holds no recorded text, so nothing was checked")
	}

	// verify -require-recorded prints the subject of a commit no agent
	// described. The planted commit is described, so add one that is not,
	// with hooks off as PlantHostile commits.
	if err := os.WriteFile(filepath.Join(dir, "undescribed.go"), []byte("package app\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	clitest.RunGit(t, dir, "add", "undescribed.go")
	subject := strings.ReplaceAll(clitest.Hostile[7]+clitest.Hostile[10]+clitest.Hostile[12], "\n", " ")
	clitest.RunGit(t, dir, "-c", "core.hooksPath="+os.DevNull, "commit", "-q", "-m", subject)
	out, err := clitest.CaptureStdout(t, func() error {
		return commands["verify"]([]string{"-require-recorded=HEAD~1..HEAD"})
	})
	clitest.CheckDisplay(t, "githints verify -require-recorded", out)
	switch {
	case err != nil && !errors.Is(err, core.ErrVerifyFailed):
		// On Windows the hostile names cannot be files, so comparing the
		// rendered markdown errors out before this check runs; the other
		// platforms cover it.
		t.Logf("verify stopped before -require-recorded: %v", err)
	case !strings.Contains(out, clitest.Anchor):
		t.Errorf("verify -require-recorded did not print the commit's subject, so nothing was checked:\n%s", out)
	}
}
