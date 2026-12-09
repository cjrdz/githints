// Package hint renders the SQLite change log into the two human-readable
// artifacts that live under .githints/: one markdown file per source file,
// and a root CHANGES.md rollup. Both are fully derived from store.Store,
// so they are always safe to delete and regenerate.
package hint

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/cjrdz/githints/internal/gitutil"
	"github.com/cjrdz/githints/internal/safefs"
	"github.com/cjrdz/githints/internal/store"
	"github.com/cjrdz/githints/internal/textsafe"
)

const dirName = ".githints"

// escape and codeSpan are the shared textsafe renderers; the short names keep
// the format strings below readable.
func escape(s string) string   { return textsafe.Markdown(s) }
func codeSpan(s string) string { return textsafe.CodeSpanText(s) }

// FilePath returns where the hint file for a repo-relative source path
// would live, e.g. "cmd/api/main.go" -> "<root>/.githints/cmd/api/main.go.md".
func FilePath(root, srcPath string) string {
	return filepath.Join(root, dirName, srcPath+".md")
}

// writeUnder writes data to a path relative to <root>/.githints, refusing to
// follow any symlink out of that directory.
//
// recorder.ValidateFilePath already rejects "..", absolute paths, and Windows
// device names, but that is a lexical check: MkdirAll and WriteFile happily
// follow a symlink. In shared mode the contents of .githints/ are committed, so
// a repository can ship .githints/x -> ../../.ssh and a record_change for
// "x/authorized_keys" would have written outside the tree.
//
// The root is .githints, not the repository: anchored at the repo root, a
// committed .githints/up -> .. plus a record for "up/CLAUDE" stayed inside the
// root and overwrote the repo's CLAUDE.md with agent-supplied text.
func writeUnder(root, rel string, data []byte) error {
	return safefs.WriteFile(filepath.Join(root, dirName), rel, data, safefs.StateDirPerm, 0o644)
}

// reservedNames are githints' own outputs at the top of .githints/. A hint for
// a source file whose hint path matches one would overwrite it.
var reservedNames = []string{"CHANGES", "INDEX"}

// reservedDirs hold githints-managed files that a hint must never land in.
// "index" holds the structural index notes; ".obsidian" the vault settings
// versions before the graph viewer seeded there, which may still hold a
// user's own settings; "notes" the notes agents and people write. A hint landing in notes/ would
// sit among them, where the notes reader would take it for one.
var reservedDirs = []string{"index", ".obsidian", "notes"}

// checkReserved refuses a source path whose hint would collide with a file
// githints writes for another purpose. The match is case-insensitive because
// macOS and Windows filesystems are.
func checkReserved(srcPath string) error {
	p := filepath.ToSlash(srcPath)
	// The recorder refuses such a path; a row written to the database
	// directly, or a file name git reported, still carries one. Its hint
	// would be a file under .githints/ whose name forges lines wherever it is
	// listed.
	if textsafe.Remove(p) != p {
		return fmt.Errorf("hint for %q: the path has control or invisible characters; not rendered", srcPath)
	}
	for _, n := range reservedNames {
		if strings.EqualFold(p, n) {
			return fmt.Errorf("hint for %q would overwrite .githints/%s.md; not rendered", srcPath, n)
		}
	}
	first, _, _ := strings.Cut(p, "/")
	for _, d := range reservedDirs {
		if strings.EqualFold(first, d) {
			return fmt.Errorf("hint for %q would land in githints' own .githints/%s/ directory; not rendered", srcPath, d)
		}
	}
	return nil
}

// RenderFile rewrites the per-file hint markdown for one source file.
func RenderFile(st *store.Store, root, srcPath string, limit int) error {
	changes, err := st.FileHistory(srcPath, limit)
	if err != nil {
		return fmt.Errorf("load history for %s: %w", srcPath, err)
	}
	if err := checkReserved(srcPath); err != nil {
		// Skipped, not fatal: a repo may legitimately contain a file named
		// CHANGES or a directory named index/, and failing here would abort
		// the post-commit loop for every other file. The row is still in the
		// store and reachable through history queries.
		fmt.Fprintf(os.Stderr, "githints: %v\n", err)
		return nil
	}
	return writeUnder(root, srcPath+".md", renderFileContent(changes, srcPath))
}

// FileMarkdown renders one file's history as the per-file hint markdown, for
// callers (the export pack) that write it somewhere other than .githints/.
func FileMarkdown(changes []store.Change, srcPath string) []byte {
	return renderFileContent(changes, srcPath)
}

func renderFileContent(changes []store.Change, srcPath string) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", escape(srcPath))
	if len(changes) == 0 {
		b.WriteString("_no recorded changes yet_\n")
	}
	for _, c := range changes {
		fmt.Fprintf(&b, "## %s\n", formatRecordedAt(c.RecordedAt, c.CreatedAt))
		fmt.Fprintf(&b, "- source: %s", escape(c.Source))
		if c.AgentID != "" {
			fmt.Fprintf(&b, " · agent: `%s`", codeSpan(c.AgentID))
		}
		if c.Branch != "" {
			fmt.Fprintf(&b, " · branch: `%s`", codeSpan(c.Branch))
		}
		if c.CommitHash != "" {
			fmt.Fprintf(&b, " · commit: `%s`", codeSpan(gitutil.ShortHash(c.CommitHash)))
		} else {
			fmt.Fprintf(&b, " · uncommitted")
		}
		if c.DiffStat != "" {
			fmt.Fprintf(&b, " · diff: %s", escape(c.DiffStat))
		}
		if c.ClockTamperWarning {
			fmt.Fprintf(&b, " · **CLOCK TAMPER WARNING**")
		}
		b.WriteString("\n\n")
		fmt.Fprintf(&b, "%s\n", escape(c.Summary))
		if c.Reason != "" {
			fmt.Fprintf(&b, "\n_why: %s_\n", escape(c.Reason))
		}
		if o := c.LatestOutcome; o != nil {
			// Only drawn when an outcome exists, so hints rendered before
			// outcomes existed still match what a re-render produces.
			fmt.Fprintf(&b, "\n**outcome: %s**", escape(o.OutcomeState))
			if o.Source != "agent" {
				b.WriteString(" (auto-detected)")
			}
			if o.Summary != "" {
				fmt.Fprintf(&b, " — %s", escape(o.Summary))
			}
			fmt.Fprintf(&b, " _(%s", formatRecordedAt(o.RecordedAt, o.CreatedAt))
			if o.AgentID != "" {
				fmt.Fprintf(&b, ", %s", escape(o.AgentID))
			}
			b.WriteString(")_\n")
		}
		b.WriteString("\n")
	}

	return []byte(b.String())
}

// RenderChangelog rewrites .githints/CHANGES.md from the most recent rows
// across the whole repo, newest first, grouped by commit.
func RenderChangelog(st *store.Store, root string, limit int) error {
	changes, err := st.RecentChanges(limit)
	if err != nil {
		return fmt.Errorf("load recent changes: %w", err)
	}

	return writeUnder(root, "CHANGES.md", renderChangelogContent(changes))
}

func renderChangelogContent(changes []store.Change) []byte {
	var b strings.Builder
	b.WriteString("# Changes\n\n")
	b.WriteString("_auto-generated by githints — do not edit by hand_\n\n")

	lastCommit := ""
	for _, c := range changes {
		if c.CommitHash != lastCommit {
			fmt.Fprintf(&b, "## %s\n\n", headingFor(c))
			lastCommit = c.CommitHash
		}
		// Escape everything agent-supplied. CHANGES.md is the file shared
		// mode commits and clients render in a webview, so it needs the same
		// treatment renderFileContent already gives the per-file hints.
		fmt.Fprintf(&b, "- `%s` (%s", codeSpan(c.FilePath), escape(c.Source))
		if c.AgentID != "" {
			fmt.Fprintf(&b, ", %s", escape(c.AgentID))
		}
		if c.ClockTamperWarning {
			fmt.Fprintf(&b, " [CLOCK TAMPER WARNING]")
		}
		fmt.Fprintf(&b, "): %s\n", escape(c.Summary))
	}

	return []byte(b.String())
}

// formatRecordedAt prefers the Go-managed Unix timestamp; falls back to the
// SQLite-created display string for legacy rows.
func formatRecordedAt(recorded int64, created string) string {
	if recorded == 0 {
		return created
	}
	return time.Unix(recorded, 0).Format(time.RFC3339)
}

func headingFor(c store.Change) string {
	when := formatRecordedAt(c.RecordedAt, c.CreatedAt)
	if c.CommitHash == "" {
		return when + " · uncommitted"
	}
	return fmt.Sprintf("%s · `%s`", when, codeSpan(gitutil.ShortHash(c.CommitHash)))
}

// VerifyRendered checks that every committed markdown file under .githints/
// matches what would be regenerated from the current store. It returns a
// slice of paths that diverged (empty slice = everything consistent). This
// catches manual edits or attacker tampering with the rendered artifacts.
func VerifyRendered(st *store.Store, root string, changelogLimit, historyLimitPerFile int) ([]string, error) {
	changes, err := st.RecentChanges(changelogLimit)
	if err != nil {
		return nil, fmt.Errorf("load recent changes: %w", err)
	}
	wantChangelog := sha256.Sum256(renderChangelogContent(changes))
	gotChangelog, err := fileSHA256(root, "CHANGES.md")
	if err != nil {
		return nil, err
	}

	var diverged []string
	if !bytes.Equal(wantChangelog[:], gotChangelog[:]) {
		diverged = append(diverged, filepath.Join(dirName, "CHANGES.md"))
	}

	files, err := st.FilesWithHistory()
	if err != nil {
		return nil, fmt.Errorf("list files with history: %w", err)
	}
	for _, f := range files {
		if checkReserved(f) != nil {
			// Never rendered, so there is nothing on disk to compare.
			continue
		}
		history, err := st.FileHistory(f, historyLimitPerFile)
		if err != nil {
			return nil, fmt.Errorf("load history for %s: %w", f, err)
		}
		want := sha256.Sum256(renderFileContent(history, f))
		got, err := fileSHA256(root, f+".md")
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(want[:], got[:]) {
			diverged = append(diverged, FilePath(root, f))
		}
	}

	return diverged, nil
}

// maxRenderedBytes caps how much of a rendered file verify will read. A
// committed .githints/ can contain anything, including a link to /dev/zero.
const maxRenderedBytes = 64 << 20

func fileSHA256(root, rel string) ([sha256.Size]byte, error) {
	data, err := safefs.ReadFile(filepath.Join(root, dirName), rel, maxRenderedBytes)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			// A missing file diverges from any non-empty expected content.
			return sha256.Sum256(nil), nil
		}
		return [sha256.Size]byte{}, err
	}
	return sha256.Sum256(data), nil
}
