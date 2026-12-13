package clitest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cjrdz/githints/internal/index"
	"github.com/cjrdz/githints/internal/index/lang"
	"github.com/cjrdz/githints/internal/store"
)

// PlantHostile fills the git repository dir with the corpus as an attacker
// could: rows go straight into .githints/store.db, so the recorder's own
// cleaning never runs; the index holds file, symbol, import and facet names a
// cloned repository could carry; notes are files on disk; and the commit it
// makes has a hostile subject. internal/store/user.go is imported by every
// hostile file, for the graph and dependents views. It returns that commit.
func PlantHostile(t *testing.T, dir string) string {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/app\n\ngo 1.23\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	RunGit(t, dir, "add", "go.mod")
	// A subject cannot hold a newline, but everything else in the corpus
	// survives git.
	subject := strings.ReplaceAll(Hostile[7]+Hostile[10]+Hostile[12], "\n", " ")
	// No hooks: this plants state, it does not record it.
	RunGit(t, dir, "-c", "core.hooksPath="+os.DevNull, "commit", "-q", "-m", subject)
	out, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	head := strings.TrimSpace(string(out))

	st, err := store.Open(filepath.Join(dir, ".githints", "store.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	at := int64(1_700_000_000)
	for i, h := range Hostile {
		commit := head
		if i%2 == 1 {
			commit = "" // pending: listed as uncommitted work
		}
		at++
		id, err := st.Insert(store.Change{
			FilePath: HostileName(i), CommitHash: commit, Branch: h, Source: "agent",
			Summary: h, Reason: h, AgentID: h, DiffHash: fmt.Sprintf("dh%d", i), RecordedAt: at,
		})
		if err != nil {
			t.Fatal(err)
		}
		at++
		if _, err := st.Insert(store.Change{
			FilePath: HostileName(i), Source: "agent", Summary: h, AgentID: h, RecordedAt: at,
			Kind: store.KindOutcome, TargetID: id, TargetDiffHash: fmt.Sprintf("dh%d", i), OutcomeState: store.OutcomeFailed,
		}); err != nil {
			t.Fatal(err)
		}
		// Every third one is then reverted, as the hook records it: the
		// hostile note comes back as the earlier note behind that revert.
		if i%3 == 0 {
			at++
			if _, err := st.Insert(store.Change{
				FilePath: HostileName(i), Source: "fallback", Summary: "Reverted by commit 0123abcd.", RecordedAt: at,
				Kind: store.KindOutcome, TargetID: id, TargetDiffHash: fmt.Sprintf("dh%d", i), OutcomeState: store.OutcomeReverted,
			}); err != nil {
				t.Fatal(err)
			}
		}
	}

	db, err := index.Open(lang.IndexDBPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	var (
		syms    []lang.Symbol
		imports []lang.Import
		facets  []lang.Detected
	)
	for i, h := range Hostile {
		name := HostileName(i)
		syms = append(syms,
			lang.Symbol{Name: h, Kind: lang.KindFunc, FilePath: name, LineStart: 1, LineEnd: 2, Signature: h},
			lang.Symbol{Name: "Target" + h, Kind: lang.KindFunc, FilePath: "internal/store/user.go", LineStart: i + 1, LineEnd: i + 1, Signature: h},
		)
		imports = append(imports,
			lang.Import{FilePath: name, ImportedPath: "example.com/app/internal/store"},
			lang.Import{FilePath: "internal/store/user.go", ImportedPath: h},
		)
		facets = append(facets, lang.Detected{FilePath: name, Facet: lang.FacetRoute, Framework: h, Name: h, Detail: h, Line: 1})
	}
	for _, step := range []error{db.InsertSymbols(syms), db.InsertImports(imports), db.InsertFacets(facets),
		db.SetMeta(lang.IndexMeta{LastIndexedAt: 1_700_000_000, LanguageCounts: map[string]int{"go": 1}})} {
		if step != nil {
			t.Fatal(step)
		}
	}
	db.Close()

	// Notes: the title is one front-matter line, so it carries everything but
	// a newline. The body may span lines by design and is shown as written,
	// so only its characters are checked; its newlines become spaces here.
	notesDir := filepath.Join(dir, ".githints", "notes")
	if err := os.MkdirAll(notesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for i, h := range Hostile {
		flat := strings.ReplaceAll(h, "\n", " ")
		note := fmt.Sprintf("---\ntitle: %s\ntags: [hostile]\nrelated_files: [%s]\n---\n\n%s\n", flat, "internal/store/user.go", flat)
		if err := os.WriteFile(filepath.Join(notesDir, fmt.Sprintf("hostile-%d.md", i)), []byte(note), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return head
}
