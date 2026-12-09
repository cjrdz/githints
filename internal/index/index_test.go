package index

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/cjrdz/githints/internal/index/lang"
)

func tempStore(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "index.db")
	st, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return st, dir
}

func TestStoreRoundTrip(t *testing.T) {
	st, _ := tempStore(t)
	defer st.Close()

	if err := st.InsertSymbols([]lang.Symbol{
		{Name: "A", Kind: lang.KindFunc, FilePath: "a.go", LineStart: 1, LineEnd: 2},
		{Name: "B", Kind: lang.KindType, FilePath: "a.go", LineStart: 4, LineEnd: 5},
		{Name: "C", Kind: lang.KindFunc, FilePath: "b.go", LineStart: 1, LineEnd: 3},
	}); err != nil {
		t.Fatalf("InsertSymbols: %v", err)
	}
	if err := st.InsertImports([]lang.Import{
		{FilePath: "b.go", ImportedPath: "a.go"},
	}); err != nil {
		t.Fatalf("InsertImports: %v", err)
	}

	if n, err := st.SymbolCount(); err != nil || n != 3 {
		t.Fatalf("SymbolCount = %d, %v", n, err)
	}
	if n, err := st.ImportCount(); err != nil || n != 1 {
		t.Fatalf("ImportCount = %d, %v", n, err)
	}
	if n, err := st.FileCount(); err != nil || n != 2 {
		t.Fatalf("FileCount = %d, %v", n, err)
	}

	files, err := st.AllIndexedFiles()
	if err != nil {
		t.Fatalf("AllIndexedFiles: %v", err)
	}
	if len(files) != 2 || files[0] != "a.go" || files[1] != "b.go" {
		t.Errorf("AllIndexedFiles = %v", files)
	}

	syms, err := st.SymbolsForFile("a.go")
	if err != nil {
		t.Fatalf("SymbolsForFile: %v", err)
	}
	if len(syms) != 2 {
		t.Fatalf("SymbolsForFile = %d", len(syms))
	}
	if syms[0].Name != "A" || syms[1].Name != "B" {
		t.Errorf("names = %v", syms)
	}

	matches, err := st.FindSymbolsByName("A", 100)
	if err != nil {
		t.Fatalf("FindSymbolsByName: %v", err)
	}
	if len(matches) != 1 || matches[0].Name != "A" {
		t.Errorf("FindSymbolsByName(A) = %v", matches)
	}

	dependents, err := st.FilesImporting("a.go")
	if err != nil {
		t.Fatalf("FilesImporting: %v", err)
	}
	if len(dependents) != 1 || dependents[0].FilePath != "b.go" {
		t.Errorf("FilesImporting = %v", dependents)
	}

	hubs, err := st.TopFilesByInDegree(10)
	if err != nil {
		t.Fatalf("TopFilesByInDegree: %v", err)
	}
	if len(hubs) != 1 || hubs[0].File != "a.go" || hubs[0].Dependents != 1 {
		t.Errorf("TopFilesByInDegree = %v", hubs)
	}
}

func TestStoreClearAndDelete(t *testing.T) {
	st, _ := tempStore(t)
	defer st.Close()

	if err := st.InsertSymbols([]lang.Symbol{
		{Name: "A", Kind: lang.KindFunc, FilePath: "a.go", LineStart: 1, LineEnd: 2},
	}); err != nil {
		t.Fatalf("InsertSymbols: %v", err)
	}
	if err := st.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if n, err := st.SymbolCount(); err != nil || n != 0 {
		t.Fatalf("SymbolCount after Clear = %d", n)
	}

	if err := st.InsertSymbols([]lang.Symbol{
		{Name: "A", Kind: lang.KindFunc, FilePath: "a.go", LineStart: 1, LineEnd: 2},
		{Name: "B", Kind: lang.KindFunc, FilePath: "b.go", LineStart: 1, LineEnd: 2},
	}); err != nil {
		t.Fatalf("InsertSymbols: %v", err)
	}
	if err := st.DeleteFile("a.go"); err != nil {
		t.Fatalf("DeleteFile: %v", err)
	}
	if n, err := st.FileCount(); err != nil || n != 1 {
		t.Fatalf("FileCount after delete = %d", n)
	}
}

func TestStoreMeta(t *testing.T) {
	st, _ := tempStore(t)
	defer st.Close()

	if err := st.SetMeta(lang.IndexMeta{
		LastIndexedAt:    123,
		FileCount:        5,
		SymbolCount:      10,
		LanguageCounts:   map[string]int{"go": 5},
		SkippedCount:     1,
		UnsupportedCount: 2,
	}); err != nil {
		t.Fatalf("SetMeta: %v", err)
	}

	meta, err := st.Meta()
	if err != nil {
		t.Fatalf("Meta: %v", err)
	}
	if meta.LastIndexedAt != 123 {
		t.Errorf("LastIndexedAt = %d", meta.LastIndexedAt)
	}
	if meta.FileCount != 5 || meta.SymbolCount != 10 {
		t.Errorf("counts = %d, %d", meta.FileCount, meta.SymbolCount)
	}
	if meta.LanguageCounts["go"] != 5 {
		t.Errorf("LanguageCounts = %v", meta.LanguageCounts)
	}
	if meta.SkippedCount != 1 || meta.UnsupportedCount != 2 {
		t.Errorf("skipped/unsupported = %d, %d", meta.SkippedCount, meta.UnsupportedCount)
	}
}

func TestFullScanIndexesGo(t *testing.T) {
	st, dir := tempStore(t)
	defer st.Close()

	root := filepath.Join(dir, "repo")
	if err := os.MkdirAll(filepath.Join(root, "cmd"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "cmd", "main.go"), []byte(`package main

import "fmt"

func main() {
	fmt.Println("hello")
}

type App struct{}

func (a *App) Run() error { return nil }
`), 0o644); err != nil {
		t.Fatalf("write main.go: %v", err)
	}
	// Initialize a git repo so check-ignore works.
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatalf("mkdir .git: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatalf("write HEAD: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".git", "refs", "heads"), 0o755); err != nil {
		t.Fatalf("mkdir refs: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "config"), []byte("[core]\n\trepositoryformatversion = 0\n"), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".git", "objects"), 0o755); err != nil {
		t.Fatalf("mkdir objects: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".git", "refs"), 0o755); err != nil {
		t.Fatalf("mkdir refs: %v", err)
	}

	if err := FullScan(st, lang.ScanOptions{Root: root, Languages: []string{"go"}, MaxFileSize: 1024, ParseTimeout: 5 * time.Second}, false, 0); err != nil {
		t.Fatalf("FullScan: %v", err)
	}

	if n, err := st.SymbolCount(); err != nil || n != 3 {
		t.Fatalf("SymbolCount = %d, %v", n, err)
	}
	if n, err := st.FileCount(); err != nil || n != 1 {
		t.Fatalf("FileCount = %d, %v", n, err)
	}

	meta, err := st.Meta()
	if err != nil {
		t.Fatalf("Meta: %v", err)
	}
	if meta.LanguageCounts["go"] != 1 {
		t.Errorf("LanguageCounts = %v", meta.LanguageCounts)
	}

	// Check that the note file exists.
	note := notePath(t, root, "cmd/main.go")
	if _, err := os.Stat(note); err != nil {
		t.Errorf("note missing: %v", err)
	}
	roll := lang.IndexRollupPath(root)
	if _, err := os.Stat(roll); err != nil {
		t.Errorf("rollup missing: %v", err)
	}

	// Verify idempotency: run again and check the symbol count is the same.
	if err := FullScan(st, lang.ScanOptions{Root: root, Languages: []string{"go"}, MaxFileSize: 1024, ParseTimeout: 5 * time.Second}, false, 0); err != nil {
		t.Fatalf("FullScan second run: %v", err)
	}
	if n, err := st.SymbolCount(); err != nil || n != 3 {
		t.Fatalf("SymbolCount after second run = %d, %v", n, err)
	}
}

// TestFullScanRendersImportedBy proves the per-file note's "Imported by"
// section reflects real importers. Dependents are stored by import path (Go
// module path, normalized TS file key), not by file path; the renderer used
// to query by raw file path, which silently matched nothing, so the section
// never appeared for any language.
func TestFullScanRendersImportedBy(t *testing.T) {
	st, dir := tempStore(t)
	defer st.Close()

	root := filepath.Join(dir, "repo")
	write := func(rel, content string) {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}
	write("go.mod", "module example.com/m\n\ngo 1.23\n")
	write("pkg/lib/lib.go", "package lib\n\nfunc Helper() {}\n")
	write("cmd/main.go", "package main\n\nimport (\n\t\"fmt\"\n\t\"example.com/m/pkg/lib\"\n)\n\nfunc main() { fmt.Println(lib.Helper) }\n")
	write("src/helper.ts", "export function helper(name: string): string {\n  return name;\n}\n")
	write("src/main.ts", "import { helper } from \"./helper\";\n\nexport const msg = helper(\"x\");\n")
	// Minimal .git so check-ignore works (same fixture as TestFullScanIndexesGo).
	write(".git/HEAD", "ref: refs/heads/main\n")
	write(".git/config", "[core]\n\trepositoryformatversion = 0\n")
	if err := os.MkdirAll(filepath.Join(root, ".git", "objects"), 0o755); err != nil {
		t.Fatalf("mkdir objects: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".git", "refs"), 0o755); err != nil {
		t.Fatalf("mkdir refs: %v", err)
	}

	if err := FullScan(st, lang.ScanOptions{Root: root, Languages: []string{"go", "typescript"}, MaxFileSize: 1024, ParseTimeout: 5 * time.Second}, false, 0); err != nil {
		t.Fatalf("FullScan: %v", err)
	}

	read := func(rel string) string {
		t.Helper()
		data, err := os.ReadFile(notePath(t, root, rel))
		if err != nil {
			t.Fatalf("read note %s: %v", rel, err)
		}
		return string(data)
	}

	goNote := read("pkg/lib/lib.go")
	if !strings.Contains(goNote, "## Imported by") || !strings.Contains(goNote, "cmd/main.go") {
		t.Errorf("Go note missing Imported by section:\n%s", goNote)
	}
	if !strings.Contains(goNote, "](../../cmd/main.go.md)") {
		t.Errorf("Go note Imported by link does not resolve to the note file:\n%s", goNote)
	}
	tsNote := read("src/helper.ts")
	if !strings.Contains(tsNote, "## Imported by") || !strings.Contains(tsNote, "src/main.ts") {
		t.Errorf("TS note missing Imported by section:\n%s", tsNote)
	}
	if !strings.Contains(tsNote, "](main.ts.md)") {
		t.Errorf("TS note Imported by link does not resolve to the note file:\n%s", tsNote)
	}

	// The rollup links hubs that map to an indexed file to that file's note,
	// and renders hubs with no file (stdlib, external packages) as plain text.
	rollData, err := os.ReadFile(lang.IndexRollupPath(root))
	if err != nil {
		t.Fatalf("read rollup: %v", err)
	}
	roll := string(rollData)
	for _, want := range []string{
		"[example.com/m/pkg/lib](index/pkg/lib/lib.go.md)",
		"[src/helper](index/src/helper.ts.md)",
		"`fmt`",
	} {
		if !strings.Contains(roll, want) {
			t.Errorf("rollup missing %q:\n%s", want, roll)
		}
	}
	if strings.Contains(roll, "[fmt]") {
		t.Errorf("stdlib hub should not be a link:\n%s", roll)
	}
}

func TestFullScanSkipsIgnoredFiles(t *testing.T) {
	st, dir := tempStore(t)
	defer st.Close()

	root := filepath.Join(dir, "repo")
	initGitRepo(t, root)
	writeGo(t, root, "tracked.go", "package main\nfunc Tracked() {}\n")
	writeGo(t, root, "ignored.go", "package main\nfunc Ignored() {}\n")
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte("ignored.go\n"), 0o644); err != nil {
		t.Fatalf("write .gitignore: %v", err)
	}

	if err := FullScan(st, lang.ScanOptions{Root: root, Languages: []string{"go"}, MaxFileSize: 1024, ParseTimeout: 5 * time.Second}, false, 0); err != nil {
		t.Fatalf("FullScan: %v", err)
	}

	if n, err := st.SymbolCount(); err != nil || n != 1 {
		t.Fatalf("SymbolCount = %d, %v", n, err)
	}
	files, _ := st.AllIndexedFiles()
	if len(files) != 1 || files[0] != "tracked.go" {
		t.Errorf("files = %v", files)
	}
}

func TestFullScanRespectsGithintsignore(t *testing.T) {
	st, dir := tempStore(t)
	defer st.Close()

	root := filepath.Join(dir, "repo")
	initGitRepo(t, root)
	writeGo(t, root, "tracked.go", "package main\nfunc Tracked() {}\n")
	writeGo(t, root, "generated.go", "package main\nfunc Generated() {}\n")
	if err := os.WriteFile(filepath.Join(root, ".githintsignore"), []byte("generated.go\n"), 0o644); err != nil {
		t.Fatalf("write .githintsignore: %v", err)
	}

	if err := FullScan(st, lang.ScanOptions{Root: root, Languages: []string{"go"}, MaxFileSize: 1024, ParseTimeout: 5 * time.Second}, false, 0); err != nil {
		t.Fatalf("FullScan: %v", err)
	}

	if n, err := st.SymbolCount(); err != nil || n != 1 {
		t.Fatalf("SymbolCount = %d, %v", n, err)
	}
	files, _ := st.AllIndexedFiles()
	if len(files) != 1 || files[0] != "tracked.go" {
		t.Errorf("files = %v", files)
	}
}

func TestFullScanGithintsignoreCannotReincludeGitignored(t *testing.T) {
	st, dir := tempStore(t)
	defer st.Close()

	root := filepath.Join(dir, "repo")
	initGitRepo(t, root)
	writeGo(t, root, "tracked.go", "package main\nfunc Tracked() {}\n")
	writeGo(t, root, "ignored.go", "package main\nfunc Ignored() {}\n")
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte("ignored.go\n"), 0o644); err != nil {
		t.Fatalf("write .gitignore: %v", err)
	}
	// .githintsignore tries to re-include ignored.go — must not work.
	if err := os.WriteFile(filepath.Join(root, ".githintsignore"), []byte("!ignored.go\n"), 0o644); err != nil {
		t.Fatalf("write .githintsignore: %v", err)
	}

	if err := FullScan(st, lang.ScanOptions{Root: root, Languages: []string{"go"}, MaxFileSize: 1024, ParseTimeout: 5 * time.Second}, false, 0); err != nil {
		t.Fatalf("FullScan: %v", err)
	}

	files, _ := st.AllIndexedFiles()
	if len(files) != 1 || files[0] != "tracked.go" {
		t.Errorf("files = %v", files)
	}
}

func TestFullScanSkipsSymlink(t *testing.T) {
	st, dir := tempStore(t)
	defer st.Close()

	root := filepath.Join(dir, "repo")
	initGitRepo(t, root)
	writeGo(t, root, "real.go", "package main\nfunc Real() {}\n")
	if err := os.Symlink(filepath.Join(root, "real.go"), filepath.Join(root, "link.go")); err != nil {
		// A file symlink needs Developer Mode or Administrator on Windows, and
		// unlike a directory link it has no junction equivalent to fall back on.
		t.Skipf("cannot create a file symlink on this platform: %v", err)
	}

	if err := FullScan(st, lang.ScanOptions{Root: root, Languages: []string{"go"}, MaxFileSize: 1024, ParseTimeout: 5 * time.Second}, false, 0); err != nil {
		t.Fatalf("FullScan: %v", err)
	}
	if n, err := st.SymbolCount(); err != nil || n != 1 {
		t.Fatalf("SymbolCount = %d, %v", n, err)
	}
}

func TestFullScanMaxFileSize(t *testing.T) {
	st, dir := tempStore(t)
	defer st.Close()

	root := filepath.Join(dir, "repo")
	initGitRepo(t, root)
	writeGo(t, root, "small.go", "package main\nfunc Small() {}\n")
	big := "package main\n" + strings.Repeat("// big\n", 1000) + "func Big() {}\n"
	writeGo(t, root, "big.go", big)

	if err := FullScan(st, lang.ScanOptions{Root: root, Languages: []string{"go"}, MaxFileSize: 64, ParseTimeout: 5 * time.Second}, false, 0); err != nil {
		t.Fatalf("FullScan: %v", err)
	}
	if n, err := st.SymbolCount(); err != nil || n != 1 {
		t.Fatalf("SymbolCount = %d, %v", n, err)
	}
	files, _ := st.AllIndexedFiles()
	if len(files) != 1 || files[0] != "small.go" {
		t.Errorf("files = %v", files)
	}
	meta, _ := st.Meta()
	if meta.SkippedCount != 1 {
		t.Errorf("SkippedCount = %d", meta.SkippedCount)
	}
}

func TestFullScanPartialWriteGuard(t *testing.T) {
	st, dir := tempStore(t)
	defer st.Close()

	root := filepath.Join(dir, "repo")
	initGitRepo(t, root)
	writeGo(t, root, "a.go", "package main\nfunc A() {}\nfunc B() {}\n")
	writeGo(t, root, "b.go", "package main\nfunc C() {}\n")

	if err := FullScan(st, lang.ScanOptions{Root: root, Languages: []string{"go"}, MaxFileSize: 1024, ParseTimeout: 5 * time.Second}, false, 0); err != nil {
		t.Fatalf("initial FullScan: %v", err)
	}
	if n, err := st.SymbolCount(); err != nil || n != 3 {
		t.Fatalf("initial SymbolCount = %d, %v", n, err)
	}

	// Delete one file, then refuse to overwrite without force.
	if err := os.Remove(filepath.Join(root, "b.go")); err != nil {
		t.Fatalf("remove b.go: %v", err)
	}
	if err := FullScan(st, lang.ScanOptions{Root: root, Languages: []string{"go"}, MaxFileSize: 1024, ParseTimeout: 5 * time.Second}, false, 0); err == nil {
		t.Fatal("expected partial-write error")
	}
	if n, err := st.SymbolCount(); err != nil || n != 3 {
		t.Fatalf("SymbolCount after refused scan = %d, %v", n, err)
	}

	// Force overwrites.
	if err := FullScan(st, lang.ScanOptions{Root: root, Languages: []string{"go"}, MaxFileSize: 1024, ParseTimeout: 5 * time.Second}, true, 0); err != nil {
		t.Fatalf("forced FullScan: %v", err)
	}
	if n, err := st.SymbolCount(); err != nil || n != 2 {
		t.Fatalf("SymbolCount after forced scan = %d, %v", n, err)
	}
}

func TestFullScanMaxBytesGuard(t *testing.T) {
	st, dir := tempStore(t)
	defer st.Close()

	root := filepath.Join(dir, "repo")
	initGitRepo(t, root)
	writeGo(t, root, "a.go", "package main\nfunc A() {}\n")

	// A tiny maxBytes always refuses because the empty SQLite file is larger than
	// the allowance, unless force overrides it.
	if err := FullScan(st, lang.ScanOptions{Root: root, Languages: []string{"go"}, MaxFileSize: 1024, ParseTimeout: 5 * time.Second}, false, 100); err == nil {
		t.Fatal("expected max_bytes error")
	}

	if err := FullScan(st, lang.ScanOptions{Root: root, Languages: []string{"go"}, MaxFileSize: 1024, ParseTimeout: 5 * time.Second}, true, 100); err != nil {
		t.Fatalf("forced FullScan: %v", err)
	}
	if n, err := st.SymbolCount(); err != nil || n != 1 {
		t.Fatalf("SymbolCount = %d, %v", n, err)
	}
}

func TestFullScanResolvesTSConfigPathsAndPrunes(t *testing.T) {
	st, dir := tempStore(t)
	defer st.Close()

	root := filepath.Join(dir, "repo")
	initGitRepo(t, root)
	write := func(rel, content string) {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		writeGo(t, root, rel, content)
	}

	write("tsconfig.json", `{
	// JSONC tolerated
	"compilerOptions": {
		"paths": {
			"@lib/*": ["./src/lib/*"],
		},
	},
}`)
	// Barrel file: re-export only, so it produces imports but zero symbols.
	write("src/lib/util/index.ts", `export * from "./format";
`)
	write("src/lib/util/format.ts", "export function format(v: string): string {\n  return v;\n}\n")
	// Consumer imports the barrel through the tsconfig alias.
	write("src/features/catalog/page.ts", `import { format } from "@lib/util";
import { helper } from "./helper";

export const title = format(helper("x"));
`)
	write("src/features/catalog/helper.ts", "export function helper(v: string): string {\n  return v;\n}\n")
	// Page with frontmatter imports only (no declarations).
	write("src/pages/about.astro", `---
import Base from "../layouts/Base.astro";
---
<Base />
`)
	write("src/layouts/Base.astro", "---\nconst x = 1;\n---\n<html />\n")

	// Plant a stale note from a "deleted" source before the scan; the full
	// scan must prune it along with its now-empty directory.
	staleNote := notePath(t, root, "src/old/deleted.ts")
	if err := os.MkdirAll(filepath.Dir(staleNote), 0o755); err != nil {
		t.Fatalf("mkdir stale: %v", err)
	}
	if err := os.WriteFile(staleNote, []byte("# src/old/deleted.ts\n"), 0o644); err != nil {
		t.Fatalf("write stale note: %v", err)
	}

	if err := FullScan(st, lang.ScanOptions{Root: root, Languages: []string{"typescript", "astro"}, MaxFileSize: 1024, ParseTimeout: 5 * time.Second}, false, 0); err != nil {
		t.Fatalf("FullScan: %v", err)
	}

	read := func(rel string) string {
		t.Helper()
		data, err := os.ReadFile(notePath(t, root, rel))
		if err != nil {
			t.Fatalf("read note %s: %v", rel, err)
		}
		return string(data)
	}

	// The alias import resolves through tsconfig paths to the barrel file,
	// so the barrel gets a note despite having no symbols, and lists its
	// dependent.
	barrel := read("src/lib/util/index.ts")
	if !strings.Contains(barrel, "## Imported by") || !strings.Contains(barrel, "page.ts") {
		t.Errorf("barrel note missing Imported by via alias resolution:\n%s", barrel)
	}

	// The consumer's note has an outbound Imports section that links the
	// alias to the barrel note and the relative import to the helper note.
	page := read("src/features/catalog/page.ts")
	if !strings.Contains(page, "## Imports") {
		t.Fatalf("consumer note missing Imports section:\n%s", page)
	}
	if !strings.Contains(page, "[src/lib/util](../../lib/util/index.ts.md)") {
		t.Errorf("alias import not linked to barrel note:\n%s", page)
	}
	if !strings.Contains(page, "[src/features/catalog/helper](helper.ts.md)") {
		t.Errorf("relative import not linked to helper note:\n%s", page)
	}

	// Import-only Astro pages get notes too.
	about := read("src/pages/about.astro")
	if !strings.Contains(about, "## Imports") || !strings.Contains(about, "Base.astro.md") {
		t.Errorf("astro page note missing linked import:\n%s", about)
	}

	// The stale note is gone, and its emptied directory was removed.
	if _, err := os.Stat(staleNote); !os.IsNotExist(err) {
		t.Errorf("stale note not pruned: %v", err)
	}
	if _, err := os.Stat(filepath.Dir(staleNote)); !os.IsNotExist(err) {
		t.Errorf("empty stale note directory not pruned: %v", err)
	}
}

func TestIncrementalScanUpdatesOnlyChangedFiles(t *testing.T) {
	st, dir := tempStore(t)
	defer st.Close()

	root := filepath.Join(dir, "repo")
	initGitRepo(t, root)
	writeGo(t, root, "a.go", "package main\nfunc A() {}\n")
	writeGo(t, root, "b.go", "package main\nfunc B() {}\n")

	if err := FullScan(st, lang.ScanOptions{Root: root, Languages: []string{"go"}, MaxFileSize: 1024, ParseTimeout: 5 * time.Second}, false, 0); err != nil {
		t.Fatalf("initial FullScan: %v", err)
	}
	if n, err := st.SymbolCount(); err != nil || n != 2 {
		t.Fatalf("initial SymbolCount = %d, %v", n, err)
	}

	// Modify b.go and delete a.go.
	writeGo(t, root, "b.go", "package main\nfunc B() {}\nfunc B2() {}\n")
	if err := os.Remove(filepath.Join(root, "a.go")); err != nil {
		t.Fatalf("remove a.go: %v", err)
	}
	if err := IncrementalScan(st, lang.ScanOptions{Root: root, Languages: []string{"go"}, MaxFileSize: 1024, ParseTimeout: 5 * time.Second}, []string{"a.go", "b.go"}, 0); err != nil {
		t.Fatalf("IncrementalScan: %v", err)
	}

	symsA, err := st.SymbolsForFile("a.go")
	if err != nil {
		t.Fatalf("SymbolsForFile a.go: %v", err)
	}
	if len(symsA) != 0 {
		t.Errorf("a.go should have been deleted, symbols = %v", symsA)
	}
	symsB, err := st.SymbolsForFile("b.go")
	if err != nil {
		t.Fatalf("SymbolsForFile b.go: %v", err)
	}
	if len(symsB) != 2 {
		t.Errorf("b.go symbols = %d, want 2", len(symsB))
	}

	meta, err := st.Meta()
	if err != nil {
		t.Fatalf("Meta: %v", err)
	}
	if meta.LastIndexedAt == 0 {
		t.Error("LastIndexedAt should be refreshed")
	}
}

// TestIncrementalScanSkipsUnknownLanguage is the regression guard for a silent
// failure mode. config.json travels in clones, so a repo naming a language that
// a teammate's older binary lacks used to abort the whole incremental scan.
// The post-commit hook only warns on a scan error, so their commit succeeded
// while the index stopped updating -- permanently, and near-invisibly.
func TestIncrementalScanSkipsUnknownLanguage(t *testing.T) {
	st, dir := tempStore(t)
	defer st.Close()

	root := filepath.Join(dir, "repo")
	initGitRepo(t, root)
	writeGo(t, root, "a.go", "package main\nfunc A() {}\n")

	opts := lang.ScanOptions{
		Root:         root,
		Languages:    []string{"go", "klingon"},
		MaxFileSize:  1024,
		ParseTimeout: 5 * time.Second,
	}
	if err := IncrementalScan(st, opts, []string{"a.go"}, 0); err != nil {
		t.Fatalf("IncrementalScan should skip the unknown language, got: %v", err)
	}

	syms, err := st.SymbolsForFile("a.go")
	if err != nil {
		t.Fatalf("SymbolsForFile: %v", err)
	}
	if len(syms) != 1 {
		t.Errorf("a.go symbols = %d, want 1; the known language must still be indexed", len(syms))
	}
}

// TestIncrementalScanFailsWhenNoLanguageIsKnown pins the other half: skipping
// every language would index nothing while reporting success, which is the
// same silent failure in a different costume.
func TestIncrementalScanFailsWhenNoLanguageIsKnown(t *testing.T) {
	st, dir := tempStore(t)
	defer st.Close()

	root := filepath.Join(dir, "repo")
	initGitRepo(t, root)
	writeGo(t, root, "a.go", "package main\nfunc A() {}\n")

	opts := lang.ScanOptions{
		Root:         root,
		Languages:    []string{"klingon"},
		MaxFileSize:  1024,
		ParseTimeout: 5 * time.Second,
	}
	if err := IncrementalScan(st, opts, []string{"a.go"}, 0); err == nil {
		t.Fatal("expected an error when no configured language is supported")
	}
}

// TestFullScanStillRejectsUnknownLanguage pins the deliberate asymmetry: the
// user ran this command, so the unsupported name is worth stopping for.
func TestFullScanStillRejectsUnknownLanguage(t *testing.T) {
	st, dir := tempStore(t)
	defer st.Close()

	root := filepath.Join(dir, "repo")
	initGitRepo(t, root)
	writeGo(t, root, "a.go", "package main\nfunc A() {}\n")

	opts := lang.ScanOptions{
		Root:         root,
		Languages:    []string{"go", "klingon"},
		MaxFileSize:  1024,
		ParseTimeout: 5 * time.Second,
	}
	err := FullScan(st, opts, false, 0)
	if err == nil {
		t.Fatal("FullScan should reject an unsupported language")
	}
	if !strings.Contains(err.Error(), "klingon") {
		t.Errorf("error should name the unsupported language, got: %v", err)
	}
}

func initGitRepo(t testing.TB, root string) {
	t.Helper()
	cmd := exec.Command("git", "init", "-q", root)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	cmd = exec.Command("git", "config", "-f", filepath.Join(root, ".git", "config"), "user.email", "test@example.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git config: %v\n%s", err, out)
	}
}

func writeGo(t *testing.T, root, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

func TestVerifyIndexReportsDriftAndCoverage(t *testing.T) {
	st, dir := tempStore(t)
	defer st.Close()

	root := filepath.Join(dir, "repo")
	initGitRepo(t, root)
	write := func(rel, content string) {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		writeGo(t, root, rel, content)
	}
	write("main.go", "package main\n\nfunc main() {}\n")
	write("ignored.go", "package main\n\nfunc Ignored() {}\n")
	write(".gitignore", "ignored.go\n")

	opts := lang.ScanOptions{Root: root, Languages: []string{"go"}, MaxFileSize: 1024, ParseTimeout: 5 * time.Second}
	if err := FullScan(st, opts, false, 0); err != nil {
		t.Fatalf("FullScan: %v", err)
	}

	// Plant drift AFTER the scan: a stale note and a ghost row.
	staleNote := notePath(t, root, "old.go")
	if err := os.MkdirAll(filepath.Dir(staleNote), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(staleNote, []byte("# old.go\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := st.InsertSymbols([]lang.Symbol{{Name: "Ghost", Kind: lang.KindFunc, FilePath: "ghost.go", LineStart: 1, LineEnd: 2}}); err != nil {
		t.Fatalf("insert ghost rows: %v", err)
	}

	report, err := VerifyIndex(st, opts)
	if err != nil {
		t.Fatalf("VerifyIndex: %v", err)
	}
	if !report.Drift() {
		t.Error("expected drift from planted stale note + ghost rows")
	}
	if len(report.StaleNotes) != 1 || report.StaleNotes[0] != "old.go" {
		t.Errorf("StaleNotes = %v", report.StaleNotes)
	}
	if len(report.GhostFiles) != 1 || report.GhostFiles[0] != "ghost.go" {
		t.Errorf("GhostFiles = %v", report.GhostFiles)
	}

	// ignored.go is gitignored: not indexed, reported with its reason.
	found := false
	for _, u := range report.Uncovered {
		if u.Path == "ignored.go" {
			found = true
			if u.Reason != "gitignored" {
				t.Errorf("ignored.go reason = %q, want gitignored", u.Reason)
			}
		}
	}
	if !found {
		t.Errorf("ignored.go missing from Uncovered: %v", report.Uncovered)
	}

	// No Obsidian vault settings: the graph viewer replaced them.
	if _, err := os.Lstat(filepath.Join(root, ".githints", ".obsidian")); !os.IsNotExist(err) {
		t.Errorf(".githints/.obsidian was created (err = %v)", err)
	}
}

// TestFullScanIndexesSpecDrivenLanguage is the end-to-end proof that a
// language shipped as a JSON spec behaves like any other: it is selectable in
// config, it is scanned, its symbols reach the database, and it renders a note
// indistinguishable from a hand-written parser's.
func TestFullScanIndexesSpecDrivenLanguage(t *testing.T) {
	st, dir := tempStore(t)
	defer st.Close()

	root := filepath.Join(dir, "repo")
	initGitRepo(t, root)

	write := func(rel, content string) {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}
	write("app/service.py", "import os\n\nTIMEOUT = 30\n\nclass Service:\n    def run(self):\n        def inner():\n            pass\n        return inner\n")

	opts := lang.ScanOptions{
		Root:         root,
		Languages:    []string{"python"},
		MaxFileSize:  1 << 20,
		ParseTimeout: 5 * time.Second,
	}
	if err := FullScan(st, opts, false, 0); err != nil {
		t.Fatalf("FullScan: %v", err)
	}

	syms, err := st.SymbolsForFile("app/service.py")
	if err != nil {
		t.Fatalf("SymbolsForFile: %v", err)
	}
	names := make([]string, 0, len(syms))
	for _, s := range syms {
		names = append(names, s.Name)
	}
	if len(names) != 3 {
		t.Fatalf("symbols = %v, want TIMEOUT, Service and run", names)
	}
	for _, s := range syms {
		if s.Name == "inner" {
			t.Error("a function-local def reached the index")
		}
	}

	meta, err := st.Meta()
	if err != nil {
		t.Fatalf("Meta: %v", err)
	}
	if meta.LanguageCounts["python"] != 1 {
		t.Errorf("language counts = %v, want one python file", meta.LanguageCounts)
	}

	note, err := os.ReadFile(filepath.Join(root, ".githints", "index", "app", "service.py.md"))
	if err != nil {
		t.Fatalf("read rendered note: %v", err)
	}
	for _, want := range []string{"## Symbols", "Service", "run", "TIMEOUT"} {
		if !strings.Contains(string(note), want) {
			t.Errorf("note is missing %q:\n%s", want, note)
		}
	}
}

// TestSymbolsCarryLanguage pins the column added for cross-language queries.
// Until now "every Python symbol" was not expressible: language was tracked
// only in aggregate, in the meta row's counts.
func TestSymbolsCarryLanguage(t *testing.T) {
	st, dir := tempStore(t)
	defer st.Close()

	root := filepath.Join(dir, "repo")
	initGitRepo(t, root)
	writeGo(t, root, "go.mod", "module example.com/m\n\ngo 1.26\n")
	writeGo(t, root, "a.go", "package main\n\nfunc FromGo() {}\n")
	if err := os.WriteFile(filepath.Join(root, "b.py"), []byte("def from_python():\n    pass\n"), 0o644); err != nil {
		t.Fatalf("write b.py: %v", err)
	}

	opts := lang.ScanOptions{
		Root:         root,
		Languages:    []string{"go", "python"},
		MaxFileSize:  1 << 20,
		ParseTimeout: 5 * time.Second,
	}
	if err := FullScan(st, opts, false, 0); err != nil {
		t.Fatalf("FullScan: %v", err)
	}

	for _, tc := range []struct{ file, symbol, language string }{
		{"a.go", "FromGo", "go"},
		{"b.py", "from_python", "python"},
	} {
		syms, err := st.SymbolsForFile(tc.file)
		if err != nil {
			t.Fatalf("SymbolsForFile %s: %v", tc.file, err)
		}
		if len(syms) != 1 {
			t.Fatalf("%s: symbols = %v", tc.file, syms)
		}
		if syms[0].Name != tc.symbol || syms[0].Language != tc.language {
			t.Errorf("%s: got %s/%q, want %s/%q", tc.file, syms[0].Name, syms[0].Language, tc.symbol, tc.language)
		}
	}
}

// TestSchemaResetOnVersionChange covers the upgrade path every existing user
// takes. CREATE TABLE IF NOT EXISTS cannot add a column, so a database written
// by an older schema must be rebuilt rather than queried with the new columns.
func TestSchemaResetOnVersionChange(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "index.db")

	st, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := st.InsertSymbols([]lang.Symbol{
		{Name: "Stale", Kind: lang.KindFunc, FilePath: "a.go", LineStart: 1, LineEnd: 1, Language: "go"},
	}); err != nil {
		t.Fatalf("InsertSymbols: %v", err)
	}
	if n, err := st.SymbolCount(); err != nil || n != 1 {
		t.Fatalf("SymbolCount = %d, %v", n, err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	// Pretend it was written by an older githints.
	stale, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if _, err := stale.db.Exec("UPDATE meta SET value = ? WHERE key = ?", "1", "schema_version"); err != nil {
		t.Fatalf("downgrade version: %v", err)
	}
	if err := stale.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("Open after version change: %v", err)
	}
	defer reopened.Close()

	if n, err := reopened.SymbolCount(); err != nil || n != 0 {
		t.Errorf("SymbolCount = %d (err %v), want 0; stale rows survived a schema change", n, err)
	}
	// The new schema must be usable straight away.
	if err := reopened.InsertSymbols([]lang.Symbol{
		{Name: "Fresh", Kind: lang.KindFunc, FilePath: "b.py", LineStart: 1, LineEnd: 1, Language: "python"},
	}); err != nil {
		t.Fatalf("InsertSymbols after reset: %v", err)
	}
	syms, err := reopened.SymbolsForFile("b.py")
	if err != nil || len(syms) != 1 || syms[0].Language != "python" {
		t.Errorf("after reset: syms = %v, err = %v", syms, err)
	}
}

// TestSchemaVersionIsRecorded stops a fresh database from being reset on the
// very next open, which would make every scan rebuild from scratch.
func TestSchemaVersionIsRecorded(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "index.db")

	st, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := st.InsertSymbols([]lang.Symbol{
		{Name: "Keep", Kind: lang.KindFunc, FilePath: "a.go", LineStart: 1, LineEnd: 1},
	}); err != nil {
		t.Fatalf("InsertSymbols: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	again, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer again.Close()
	if n, err := again.SymbolCount(); err != nil || n != 1 {
		t.Errorf("SymbolCount = %d (err %v), want the row to survive a plain reopen", n, err)
	}
}

// TestPreVersioningSchemaResetIsAnnounced covers the upgrade every existing
// user takes. Such a database has no schema_version row at all, so it looks
// identical to a brand-new file unless the tables are inspected -- and
// resetting someone's index silently is the one outcome worth avoiding.
func TestPreVersioningSchemaResetIsAnnounced(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "index.db")

	st, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if _, err := st.db.Exec("DELETE FROM meta WHERE key = ?", "schema_version"); err != nil {
		t.Fatalf("remove version row: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	stderr, err := captureStderr(func() error {
		reopened, err := Open(path)
		if err != nil {
			return err
		}
		return reopened.Close()
	})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if !strings.Contains(stderr, "pre-versioning") {
		t.Errorf("reset was not announced, stderr = %q", stderr)
	}
	if !strings.Contains(stderr, "githints index") {
		t.Errorf("message should say how to rebuild, stderr = %q", stderr)
	}
}

// TestFreshDatabaseResetIsSilent is the other half: a new index must not
// announce a reset that did not happen.
func TestFreshDatabaseResetIsSilent(t *testing.T) {
	dir := t.TempDir()
	stderr, err := captureStderr(func() error {
		st, err := Open(filepath.Join(dir, "index.db"))
		if err != nil {
			return err
		}
		return st.Close()
	})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if stderr != "" {
		t.Errorf("a fresh database should be silent, stderr = %q", stderr)
	}
}

// captureStderr redirects os.Stderr for the duration of fn. Safe only for
// small outputs: fn completes before the pipe is drained.
func captureStderr(fn func() error) (string, error) {
	r, w, err := os.Pipe()
	if err != nil {
		return "", err
	}
	orig := os.Stderr
	os.Stderr = w

	runErr := fn()

	os.Stderr = orig
	_ = w.Close()
	out, readErr := io.ReadAll(r)
	_ = r.Close()
	if readErr != nil {
		return "", readErr
	}
	return string(out), runErr
}

// TestFullScanDetectsFacets is the end-to-end proof that framework detection
// reaches the database: a Django project must yield models and routes, and
// incremental rescans must not duplicate or strand them.
func TestFullScanDetectsFacets(t *testing.T) {
	st, dir := tempStore(t)
	defer st.Close()

	root := filepath.Join(dir, "repo")
	initGitRepo(t, root)
	write := func(rel, content string) {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}
	write("app/models.py", "from django.db import models\n\nclass Article(models.Model):\n    pass\n")
	write("app/urls.py", "from django.urls import path\n\nurlpatterns = [\n    path(\"articles/\", views.index),\n]\n")

	opts := lang.ScanOptions{
		Root:         root,
		Languages:    []string{"python"},
		MaxFileSize:  1 << 20,
		ParseTimeout: 5 * time.Second,
	}
	if err := FullScan(st, opts, false, 0); err != nil {
		t.Fatalf("FullScan: %v", err)
	}

	models, err := st.Facets(FacetFilter{Facet: lang.FacetModel})
	if err != nil {
		t.Fatalf("Facets: %v", err)
	}
	if len(models) != 1 || models[0].Name != "Article" || models[0].Framework != "django" {
		t.Errorf("models = %v", models)
	}
	routes, err := st.Facets(FacetFilter{Facet: lang.FacetRoute})
	if err != nil {
		t.Fatalf("Facets: %v", err)
	}
	if len(routes) != 1 || routes[0].Name != "articles/" {
		t.Errorf("routes = %v", routes)
	}

	// Rescanning the same file must replace its facets, not add to them.
	if err := IncrementalScan(st, opts, []string{"app/models.py"}, 0); err != nil {
		t.Fatalf("IncrementalScan: %v", err)
	}
	models, err = st.Facets(FacetFilter{Facet: lang.FacetModel})
	if err != nil {
		t.Fatalf("Facets: %v", err)
	}
	if len(models) != 1 {
		t.Errorf("after rescan models = %v, want 1; facets were duplicated", models)
	}

	// Removing the model must remove its facet.
	write("app/models.py", "from django.db import models\n\n# gone\n")
	if err := IncrementalScan(st, opts, []string{"app/models.py"}, 0); err != nil {
		t.Fatalf("IncrementalScan: %v", err)
	}
	models, err = st.Facets(FacetFilter{Facet: lang.FacetModel})
	if err != nil {
		t.Fatalf("Facets: %v", err)
	}
	if len(models) != 0 {
		t.Errorf("after removal models = %v, want none; the facet was stranded", models)
	}

	// The route in the untouched file must survive an unrelated rescan.
	routes, err = st.Facets(FacetFilter{Facet: lang.FacetRoute})
	if err != nil {
		t.Fatalf("Facets: %v", err)
	}
	if len(routes) != 1 {
		t.Errorf("routes = %v, want the untouched file's route to survive", routes)
	}
}

// TestFacetOnlyFileIsRendered covers a file that declares nothing and imports
// nothing but still matches a detector. Such a file held facet rows that no
// note ever showed, because the rendered set came from symbols and imports
// alone.
func TestFacetOnlyFileIsRendered(t *testing.T) {
	st, dir := tempStore(t)
	defer st.Close()

	root := filepath.Join(dir, "repo")
	initGitRepo(t, root)
	if err := os.WriteFile(filepath.Join(root, "a.py"), []byte("x = 1\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := FullScan(st, lang.ScanOptions{
		Root: root, Languages: []string{"python"},
		MaxFileSize: 1 << 20, ParseTimeout: 5 * time.Second,
	}, false, 0); err != nil {
		t.Fatalf("FullScan: %v", err)
	}

	// Inject a facet for a file with no symbols and no imports, the shape a
	// path-gated detector produces.
	if err := st.InsertFacets([]lang.Detected{{
		FilePath: "a.py", Facet: lang.FacetMigration, Framework: "django", Name: "Migration", Line: 1,
	}}); err != nil {
		t.Fatalf("InsertFacets: %v", err)
	}

	files, err := st.AllIndexedFiles()
	if err != nil {
		t.Fatalf("AllIndexedFiles: %v", err)
	}
	found := false
	for _, f := range files {
		if f == "a.py" {
			found = true
		}
	}
	if !found {
		t.Errorf("a facet-only file is missing from AllIndexedFiles: %v", files)
	}
}

// TestFacetQueryFilters pins the filtering the CLI and MCP tool rely on,
// including that the limit is applied rather than advisory.
func TestFacetQueryFilters(t *testing.T) {
	st, _ := tempStore(t)
	defer st.Close()

	if err := st.InsertFacets([]lang.Detected{
		{FilePath: "a.py", Facet: lang.FacetModel, Framework: "django", Name: "A", Line: 1},
		{FilePath: "b.py", Facet: lang.FacetRoute, Framework: "django", Name: "/x", Line: 2},
		{FilePath: "c.go", Facet: lang.FacetRoute, Framework: "chi", Name: "/y", Line: 3},
	}); err != nil {
		t.Fatalf("InsertFacets: %v", err)
	}

	for _, tc := range []struct {
		name   string
		filter FacetFilter
		want   int
	}{
		{"all", FacetFilter{}, 3},
		{"byFacet", FacetFilter{Facet: lang.FacetRoute}, 2},
		{"byFramework", FacetFilter{Framework: "chi"}, 1},
		{"byFile", FacetFilter{File: "a.py"}, 1},
		{"combined", FacetFilter{Facet: lang.FacetRoute, Framework: "django"}, 1},
		{"limited", FacetFilter{Limit: 2}, 2},
		{"noMatch", FacetFilter{Framework: "rails"}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := st.Facets(tc.filter)
			if err != nil {
				t.Fatalf("Facets: %v", err)
			}
			if len(got) != tc.want {
				t.Errorf("got %d facets, want %d: %v", len(got), tc.want, got)
			}
		})
	}

	breakdown, err := st.FacetBreakdown()
	if err != nil {
		t.Fatalf("FacetBreakdown: %v", err)
	}
	if len(breakdown) != 3 {
		t.Errorf("breakdown = %v, want one row per facet/framework pair", breakdown)
	}
}

// TestBatchedIgnoreMatchesPerPath is the correctness proof for batching the
// ignore check. The batched path is an optimization only if it answers exactly
// what the per-path check answers, including the two-pass ordering that keeps
// .githintsignore subtract-only.
func TestBatchedIgnoreMatchesPerPath(t *testing.T) {
	root := filepath.Join(t.TempDir(), "repo")
	initGitRepo(t, root)

	write := func(rel, content string) {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}

	write(".gitignore", "*.gen.go\nvendor/\nsecret.txt\n")
	// .githintsignore may only subtract further; it can never re-include a
	// file .gitignore already excluded.
	write(".githintsignore", "fixtures/\n!*.gen.go\n")

	rels := []string{
		"main.go",
		"api.gen.go",
		"vendor/dep.go",
		"secret.txt",
		"fixtures/sample.go",
		"pkg/real.go",
		"a file with spaces.go",
	}
	for _, rel := range rels {
		write(rel, "package p\n")
	}

	batched := resolveIgnored(root, rels)
	perPath := perPathIgnored(root, rels)

	for _, rel := range rels {
		if batched[rel] != perPath[rel] {
			t.Errorf("%s: batched=%v per-path=%v", rel, batched[rel], perPath[rel])
		}
	}

	// Spot-check the semantics themselves, so a change that broke both the
	// same way would still be caught.
	for rel, want := range map[string]bool{
		"main.go":            false,
		"api.gen.go":         true, // .gitignore
		"vendor/dep.go":      true, // .gitignore
		"secret.txt":         true, // .gitignore
		"fixtures/sample.go": true, // .githintsignore
		"pkg/real.go":        false,
	} {
		if batched[rel] != want {
			t.Errorf("%s: ignored=%v, want %v", rel, batched[rel], want)
		}
	}
}

// TestBatchedIgnoreHandlesEmptyAndAllIgnored covers the edges of the batched
// call: git exits 1 when nothing matches, which is an answer rather than a
// failure.
func TestBatchedIgnoreHandlesEmptyAndAllIgnored(t *testing.T) {
	root := filepath.Join(t.TempDir(), "repo")
	initGitRepo(t, root)
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte("*.log\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	if got := resolveIgnored(root, nil); len(got) != 0 {
		t.Errorf("empty input returned %v", got)
	}
	// Nothing matches: git exits 1.
	if got := resolveIgnored(root, []string{"a.go", "b.go"}); len(got) != 0 {
		t.Errorf("nothing should be ignored, got %v", got)
	}
	// Everything matches.
	got := resolveIgnored(root, []string{"a.log", "b.log"})
	if !got["a.log"] || !got["b.log"] {
		t.Errorf("both should be ignored, got %v", got)
	}
}

// TestWithTxRollsBack pins the transaction that wraps every batch insert.
// Before it each row was its own implicit transaction, so a failure partway
// through left the earlier rows written -- a file half in the index, which no
// caller could detect.
//
// The failure is injected rather than provoked with bad data: SQLite accepts
// far more than the schema suggests (a NUL byte in a TEXT column inserts
// happily), so a test relying on invalid input would pass without ever
// exercising a rollback.
func TestWithTxRollsBack(t *testing.T) {
	st, _ := tempStore(t)
	defer st.Close()

	wantErr := errors.New("injected failure")
	err := st.withTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(
			"INSERT INTO symbols (name, kind, file_path, line_start, line_end, signature, language) VALUES (?,?,?,?,?,?,?)",
			"Ghost", "func", "a.go", 1, 1, "", "go"); err != nil {
			return err
		}
		// The row exists inside the transaction...
		var n int
		if err := tx.QueryRow("SELECT COUNT(*) FROM symbols").Scan(&n); err != nil {
			return err
		}
		if n != 1 {
			t.Errorf("inside the transaction SymbolCount = %d, want 1", n)
		}
		return wantErr
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("withTx returned %v, want the callback's error", err)
	}

	// ...and must be gone after the rollback.
	if n, err := st.SymbolCount(); err != nil || n != 0 {
		t.Errorf("SymbolCount = %d (err %v), want 0; the transaction did not roll back", n, err)
	}
}

func TestWithTxCommits(t *testing.T) {
	st, _ := tempStore(t)
	defer st.Close()

	if err := st.withTx(func(tx *sql.Tx) error {
		_, err := tx.Exec(
			"INSERT INTO symbols (name, kind, file_path, line_start, line_end, signature, language) VALUES (?,?,?,?,?,?,?)",
			"Kept", "func", "a.go", 1, 1, "", "go")
		return err
	}); err != nil {
		t.Fatalf("withTx: %v", err)
	}
	if n, err := st.SymbolCount(); err != nil || n != 1 {
		t.Errorf("SymbolCount = %d (err %v), want 1", n, err)
	}
}

// TestIncrementalScanReplacesFileRows checks the delete-then-insert rewrite
// still produces the right rows now that each half runs in its own
// transaction.
func TestIncrementalScanReplacesFileRows(t *testing.T) {
	st, dir := tempStore(t)
	defer st.Close()

	root := filepath.Join(dir, "repo")
	initGitRepo(t, root)
	writeGo(t, root, "a.go", "package main\n\nfunc One() {}\nfunc Two() {}\n")

	opts := lang.ScanOptions{
		Root: root, Languages: []string{"go"},
		MaxFileSize: 1 << 20, ParseTimeout: 5 * time.Second,
	}
	if err := FullScan(st, opts, false, 0); err != nil {
		t.Fatalf("FullScan: %v", err)
	}

	writeGo(t, root, "a.go", "package main\n\nfunc One() {}\nfunc Two() {}\nfunc Three() {}\n")
	if err := IncrementalScan(st, opts, []string{"a.go"}, 0); err != nil {
		t.Fatalf("IncrementalScan: %v", err)
	}
	syms, err := st.SymbolsForFile("a.go")
	if err != nil {
		t.Fatalf("SymbolsForFile: %v", err)
	}
	if len(syms) != 3 {
		t.Errorf("symbols = %d, want 3 after the rewrite", len(syms))
	}
}

// TestFullScanIsDeterministic is the guarantee parallel parsing must not
// break. Rendered notes are committed in shared mode, so a scan that emitted
// results in completion order would produce a different diff on every run for
// no reason.
//
// Repeated because a race that reorders results may not show on one run.
func TestFullScanIsDeterministic(t *testing.T) {
	root := filepath.Join(t.TempDir(), "repo")
	initGitRepo(t, root)

	write := func(rel, content string) {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}
	write("go.mod", "module example.com/m\n\ngo 1.26\n")

	// Enough files, across enough directories, that a pool has real
	// opportunity to finish out of order.
	for i := range 60 {
		write(fmt.Sprintf("pkg/p%d/file%d.go", i/10, i),
			fmt.Sprintf("package p%d\n\nimport \"fmt\"\n\nfunc Fn%d() { fmt.Println(%d) }\n\ntype T%d struct{}\n", i/10, i, i, i))
	}
	for i := range 40 {
		write(fmt.Sprintf("src/m%d/mod%d.ts", i/10, i),
			fmt.Sprintf("export function fn%d(a: string): string { return a; }\nexport class K%d {}\n", i, i))
	}

	opts := lang.ScanOptions{
		Root: root, Languages: []string{"go", "typescript"},
		MaxFileSize: 1 << 20, ParseTimeout: 5 * time.Second,
	}

	snapshot := func() (string, map[string]string) {
		t.Helper()
		st, err := Open(filepath.Join(t.TempDir(), "index.db"))
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		defer st.Close()
		if err := FullScan(st, opts, true, 0); err != nil {
			t.Fatalf("FullScan: %v", err)
		}

		// Symbol order as stored, which is what the notes are rendered from.
		files, err := st.AllIndexedFiles()
		if err != nil {
			t.Fatalf("AllIndexedFiles: %v", err)
		}
		var order strings.Builder
		for _, f := range files {
			syms, err := st.SymbolsForFile(f)
			if err != nil {
				t.Fatalf("SymbolsForFile: %v", err)
			}
			for _, s := range syms {
				fmt.Fprintf(&order, "%s:%s:%d\n", s.FilePath, s.Name, s.LineStart)
			}
		}

		notes := map[string]string{}
		noteRoot := filepath.Join(root, ".githints", "index")
		if err := filepath.WalkDir(noteRoot, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(noteRoot, path)
			notes[filepath.ToSlash(rel)] = string(data)
			return nil
		}); err != nil {
			t.Fatalf("walk notes: %v", err)
		}
		return order.String(), notes
	}

	firstOrder, firstNotes := snapshot()
	if len(firstNotes) == 0 {
		t.Fatal("no notes rendered")
	}

	// The checks above would hold even if results came back in completion
	// order, because every read path sorts in SQL. Insertion order is the
	// thing a worker pool can actually disturb, so assert it directly: rows
	// must have been written in walk order.
	assertInsertionOrder(t, root, opts)

	for run := range 4 {
		order, notes := snapshot()
		if order != firstOrder {
			t.Fatalf("run %d: symbol order differs from the first scan", run+2)
		}
		if len(notes) != len(firstNotes) {
			t.Fatalf("run %d: %d notes, want %d", run+2, len(notes), len(firstNotes))
		}
		for name, body := range firstNotes {
			if notes[name] != body {
				t.Fatalf("run %d: note %s differs:\n--- first ---\n%s\n--- now ---\n%s", run+2, name, body, notes[name])
			}
		}
	}
}

// assertInsertionOrder checks rows were written in walk order, which is the
// property a worker pool can disturb and which the sorted read paths would
// otherwise hide.
func assertInsertionOrder(t *testing.T, root string, opts lang.ScanOptions) {
	t.Helper()

	st, err := Open(filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()
	if err := FullScan(st, opts, true, 0); err != nil {
		t.Fatalf("FullScan: %v", err)
	}

	rows, err := st.db.Query("SELECT file_path FROM symbols ORDER BY id")
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	defer rows.Close()

	var seen []string
	last := ""
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			t.Fatalf("scan: %v", err)
		}
		if p != last {
			seen = append(seen, p)
			last = p
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows: %v", err)
	}
	if len(seen) < 2 {
		t.Fatalf("expected many files, saw %d", len(seen))
	}
	for i := 1; i < len(seen); i++ {
		if seen[i] < seen[i-1] {
			t.Fatalf("rows written out of walk order: %q came after %q", seen[i], seen[i-1])
		}
	}
}

// TestIncrementalScanEnforcesMaxBytes closes a gap the audit found: FullScan
// has always enforced the cap, but IncrementalScan took no cap at all. That is
// the path that runs on every commit, so an index could grow past the
// configured limit indefinitely, one commit at a time -- which is the only way
// an index actually gets large in practice.
func TestIncrementalScanEnforcesMaxBytes(t *testing.T) {
	st, dir := tempStore(t)
	defer st.Close()

	root := filepath.Join(dir, "repo")
	initGitRepo(t, root)
	writeGo(t, root, "go.mod", "module example.com/m\n\ngo 1.26\n")
	for i := range 20 {
		writeGo(t, root, fmt.Sprintf("f%d.go", i),
			fmt.Sprintf("package main\n\nfunc Fn%d() {}\nfunc Gn%d() {}\n", i, i))
	}

	opts := lang.ScanOptions{
		Root: root, Languages: []string{"go"},
		MaxFileSize: 1 << 20, ParseTimeout: 5 * time.Second,
	}
	paths := make([]string, 0, 20)
	for i := range 20 {
		paths = append(paths, fmt.Sprintf("f%d.go", i))
	}

	// A cap far below the existing database refuses outright.
	err := IncrementalScan(st, opts, paths, 1)
	if err == nil {
		t.Fatal("a scan under a cap smaller than the index should refuse")
	}
	// Specifically the up-front refusal, not the running-budget one: an index
	// already over the cap should say so rather than reporting the first file
	// it happened to reach.
	if !strings.Contains(err.Error(), "at or over max_bytes") {
		t.Errorf("error should be the up-front refusal, got: %v", err)
	}

	// No cap indexes everything.
	if err := IncrementalScan(st, opts, paths, 0); err != nil {
		t.Fatalf("uncapped IncrementalScan: %v", err)
	}
	full, err := st.SymbolCount()
	if err != nil {
		t.Fatalf("SymbolCount: %v", err)
	}
	if full != 40 {
		t.Fatalf("SymbolCount = %d, want 40", full)
	}
}

// TestIncrementalScanStopsAtTheCap checks the cap stops the scan partway
// rather than only refusing up front, and that the message names the file it
// stopped on.
func TestIncrementalScanStopsAtTheCap(t *testing.T) {
	st, dir := tempStore(t)
	defer st.Close()

	root := filepath.Join(dir, "repo")
	initGitRepo(t, root)
	writeGo(t, root, "go.mod", "module example.com/m\n\ngo 1.26\n")

	// Many symbols per file, so the running budget is crossed mid-scan rather
	// than on the first file.
	var body strings.Builder
	body.WriteString("package main\n\n")
	for i := range 200 {
		fmt.Fprintf(&body, "func LongerFunctionName%d() {}\n", i)
	}
	paths := make([]string, 0, 10)
	for i := range 10 {
		name := fmt.Sprintf("f%d.go", i)
		writeGo(t, root, name, body.String())
		paths = append(paths, name)
	}

	opts := lang.ScanOptions{
		Root: root, Languages: []string{"go"},
		MaxFileSize: 1 << 20, ParseTimeout: 5 * time.Second,
	}

	// Sized to admit some files but not all: the database starts near empty,
	// and each file costs roughly 200 rows.
	cap := int(currentIndexBytes(st)) + 120_000
	err := IncrementalScan(st, opts, paths, cap)
	if err == nil {
		t.Fatal("expected the scan to stop at the cap")
	}
	if !strings.Contains(err.Error(), "max_bytes") || !strings.Contains(err.Error(), ".go") {
		t.Errorf("error should name the cap and the file it stopped on, got: %v", err)
	}

	// What was written before the cap stays: the index is incomplete, not
	// corrupt.
	n, err := st.SymbolCount()
	if err != nil {
		t.Fatalf("SymbolCount: %v", err)
	}
	if n == 0 {
		t.Error("nothing was indexed; the cap should stop the scan, not undo it")
	}
	if n >= 2000 {
		t.Errorf("SymbolCount = %d; the cap did not stop the scan", n)
	}
}

// IncrementalScan used os.Stat, which follows the link, so shouldSkipFile
// never saw a symlink and a committed leak.go -> <secret outside the repo> was
// read into the index. Both a file link and a directory link out of the repo
// must be skipped.
func TestIncrementalScanDoesNotFollowSymlinksOut(t *testing.T) {
	st, dir := tempStore(t)
	defer st.Close()

	root := filepath.Join(dir, "repo")
	initGitRepo(t, root)
	outside := filepath.Join(dir, "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	writeGo(t, outside, "secret.go", "package secret\nfunc LeakedSecret() {}\n")
	if err := os.Symlink(filepath.Join(outside, "secret.go"), filepath.Join(root, "leak.go")); err != nil {
		t.Skipf("cannot create a file symlink on this platform: %v", err)
	}
	if err := os.Symlink(filepath.Join("..", "outside"), filepath.Join(root, "pkg")); err != nil {
		t.Skipf("cannot create a directory symlink on this platform: %v", err)
	}

	opts := lang.ScanOptions{Root: root, Languages: []string{"go"}, MaxFileSize: 1024, ParseTimeout: 5 * time.Second}
	if err := IncrementalScan(st, opts, []string{"leak.go", "pkg/secret.go"}, 0); err != nil {
		t.Fatalf("IncrementalScan: %v", err)
	}
	if syms, err := st.FindSymbolsByName("LeakedSecret", 100); err != nil || len(syms) != 0 {
		t.Fatalf("symbols from outside the repo were indexed: %v, %v", syms, err)
	}
}

// pruneStaleNotes walked and deleted with plain os calls, so a clone shipping
// .githints -> <elsewhere> turned the prune into "delete every .md file under
// <elsewhere>/index".
func TestPruneDoesNotFollowLinkedGithintsDir(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "repo")
	victim := filepath.Join(dir, "victim")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(victim, "index"), 0o755); err != nil {
		t.Fatal(err)
	}
	keepMe := filepath.Join(victim, "index", "notes.md")
	if err := os.WriteFile(keepMe, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..", "victim"), filepath.Join(root, ".githints")); err != nil {
		t.Skipf("cannot create a directory symlink on this platform: %v", err)
	}

	pruneStaleNotes(root, map[string]struct{}{})

	if _, err := os.Stat(keepMe); err != nil {
		t.Fatalf("prune deleted a file outside the repo: %v", err)
	}
}

func TestFindSymbolsByNameBoundsInSQL(t *testing.T) {
	st, dir := tempStore(t)
	defer st.Close()
	root := filepath.Join(dir, "repo")
	initGitRepo(t, root)
	var src strings.Builder
	src.WriteString("package main\n")
	for i := range 50 {
		fmt.Fprintf(&src, "func F%d() {}\n", i)
	}
	writeGo(t, root, "many.go", src.String())
	if err := FullScan(st, lang.ScanOptions{Root: root, Languages: []string{"go"}, MaxFileSize: 1 << 20, ParseTimeout: 5 * time.Second}, false, 0); err != nil {
		t.Fatalf("FullScan: %v", err)
	}
	got, err := st.FindSymbolsByName("F", 7)
	if err != nil || len(got) != 7 {
		t.Fatalf("FindSymbolsByName(F, 7) = %d rows, %v", len(got), err)
	}
	if _, err := st.FindSymbolsByName("", 7); err == nil {
		t.Fatal("empty name accepted")
	}
}

// TestScanLanguagesAreRecordedAndExplained is the FastAPI report: a Python
// file in a repository indexing only Go was counted as "unsupported" and
// nothing said why. The scan now names the language left out, records what it
// ran with, and the hook and doctor say when the enabled set has outgrown it.
func TestScanLanguagesAreRecordedAndExplained(t *testing.T) {
	st, dir := tempStore(t)
	defer st.Close()

	root := filepath.Join(dir, "repo")
	if err := os.MkdirAll(filepath.Join(root, "app"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	initGitRepo(t, root)
	writeGo(t, root, "main.go", "package main\n\nfunc main() {}\n")
	writeGo(t, root, "app/main.py", "from fastapi import FastAPI\n\napp = FastAPI()\n\n@app.get(\"/health\")\ndef health():\n    return {}\n")
	opts := func(langs ...string) lang.ScanOptions {
		return lang.ScanOptions{Root: root, Languages: langs, MaxFileSize: 1 << 16, ParseTimeout: 5 * time.Second}
	}

	stderr, err := captureStderr(func() error { return FullScan(st, opts("go"), false, 0) })
	if err != nil {
		t.Fatalf("FullScan go: %v", err)
	}
	if !strings.Contains(stderr, `1 python file(s) not indexed: "python" is not in index.languages`) {
		t.Errorf("scan did not name the disabled language; stderr:\n%s", stderr)
	}
	if why, err := st.LanguagesStaleness([]string{"go", "python"}); err != nil || why != "not built with python" {
		t.Errorf("staleness = %q, %v; want %q", why, err, "not built with python")
	}

	stderr, err = captureStderr(func() error { return IncrementalScan(st, opts("auto"), []string{"main.go"}, 0) })
	if err != nil {
		t.Fatalf("IncrementalScan: %v", err)
	}
	if !strings.Contains(stderr, "run `githints index` once") {
		t.Errorf("hook did not ask for a rebuild after languages were added; stderr:\n%s", stderr)
	}

	if err := FullScan(st, opts("auto"), false, 0); err != nil {
		t.Fatalf("FullScan auto: %v", err)
	}
	meta, err := st.Meta()
	if err != nil {
		t.Fatalf("Meta: %v", err)
	}
	if meta.LanguageCounts["python"] != 1 || meta.LanguageCounts["go"] != 1 {
		t.Errorf("language counts = %v, want one go and one python file", meta.LanguageCounts)
	}
	all := lang.ParserNames(mustResolve(t, root, "auto"))
	if why, err := st.LanguagesStaleness(all); err != nil || why != "" {
		t.Errorf("staleness after an auto scan = %q, %v; want none", why, err)
	}

	// An index from before languages were recorded cannot vouch for any.
	if err := st.metaSet("indexed_languages", ""); err != nil {
		t.Fatalf("metaSet: %v", err)
	}
	if why, _ := st.LanguagesStaleness(all); !strings.Contains(why, "built before") {
		t.Errorf("staleness of an unrecorded index = %q, want it reported", why)
	}
}

func mustResolve(t *testing.T, root string, names ...string) []lang.LanguageParser {
	t.Helper()
	parsers, _, err := lang.NewRegistryForRoot(root).ResolveKnownLanguages(names)
	if err != nil {
		t.Fatalf("resolve %v: %v", names, err)
	}
	return parsers
}

// TestHookWarnsWhenAManifestChanges: a manifest decides which frameworks
// every file below it is detected with, and the hook only rescans the files a
// commit touched.
func TestHookWarnsWhenAManifestChanges(t *testing.T) {
	st, dir := tempStore(t)
	defer st.Close()
	root := filepath.Join(dir, "repo")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	initGitRepo(t, root)
	writeGo(t, root, "main.go", "package main\n\nfunc main() {}\n")
	writeGo(t, root, "requirements.txt", "fastapi\n")
	opts := lang.ScanOptions{Root: root, Languages: []string{"auto"}, MaxFileSize: 1 << 16, ParseTimeout: 5 * time.Second}

	stderr, err := captureStderr(func() error { return IncrementalScan(st, opts, []string{"main.go"}, 0) })
	if err != nil {
		t.Fatalf("IncrementalScan: %v", err)
	}
	if strings.Contains(stderr, "re-detect frameworks") {
		t.Errorf("warned without a manifest change:\n%s", stderr)
	}
	stderr, err = captureStderr(func() error { return IncrementalScan(st, opts, []string{"main.go", "requirements.txt"}, 0) })
	if err != nil {
		t.Fatalf("IncrementalScan: %v", err)
	}
	if !strings.Contains(stderr, "requirements.txt changed; run `githints index` to re-detect frameworks") {
		t.Errorf("no warning after a manifest change:\n%s", stderr)
	}
}

// TestIgnoredDirsMatchesPerDirectoryChecks: the batched, level-by-level
// directory check decides exactly what one check-ignore per directory did,
// for every directory the walk would reach.
func TestIgnoredDirsMatchesPerDirectoryChecks(t *testing.T) {
	root := t.TempDir()
	initGitRepo(t, root)
	for _, d := range []string{
		"src/app", "src/app/node_modules/pkg", "node_modules/a/b", "dist", "build/keep", "build/drop",
		"generated/api", "docs/with space", "vendor/x",
	} {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(d)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeGo(t, root, ".gitignore", "node_modules/\ndist\nbuild/*\n!build/keep/\n")
	writeGo(t, root, ".githintsignore", "generated/\nvendor\n")

	got := ignoredDirs(root)

	want := map[string]bool{}
	var walk func(dir string)
	walk = func(dir string) {
		entries, _ := os.ReadDir(filepath.Join(root, filepath.FromSlash(dir)))
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			rel := e.Name()
			if dir != "." {
				rel = dir + "/" + rel
			}
			if rel == ".git" || rel == ".githints" {
				continue
			}
			if shouldIgnoreFile(root, rel) {
				want[rel] = true
				continue
			}
			walk(rel)
		}
	}
	walk(".")

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("batched %v\nper-directory %v", got, want)
	}
	for _, d := range []string{"node_modules", "src/app/node_modules", "dist", "build/drop", "generated", "vendor"} {
		if !got[d] {
			t.Errorf("%s should be ignored", d)
		}
	}
	for _, d := range []string{"build/keep", "docs/with space", "src/app"} {
		if got[d] {
			t.Errorf("%s should not be ignored", d)
		}
	}
}

// notePath is the index note of a repository-relative source path.
func notePath(t *testing.T, root, src string) string {
	t.Helper()
	p, _, err := lang.IndexNotePath(root, src)
	if err != nil {
		t.Fatalf("note path for %s: %v", src, err)
	}
	return p
}
