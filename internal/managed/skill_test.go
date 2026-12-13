package managed

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/cjrdz/githints/skills"
)

func TestSkillStateAndWrite(t *testing.T) {
	root := t.TempDir()
	rel := SkillFile(filepath.Join(".claude", "skills"))
	state := func() SkillState {
		t.Helper()
		s, err := SkillStateAt(root, rel)
		if err != nil {
			t.Fatalf("SkillStateAt: %v", err)
		}
		return s
	}
	if got := state(); got != SkillAbsent {
		t.Fatalf("before writing: %v, want absent", got)
	}
	if err := WriteSkill(root, rel); err != nil {
		t.Fatalf("WriteSkill: %v", err)
	}
	if got := state(); got != SkillCurrent {
		t.Fatalf("after writing: %v, want current", got)
	}

	path := filepath.Join(root, rel)
	write := func(data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// A Windows checkout with autocrlf holds the same skill with CRLF.
	write(bytes.ReplaceAll(skills.Githints, []byte("\n"), []byte("\r\n")))
	if got := state(); got != SkillCurrent {
		t.Errorf("CRLF copy: %v, want current", got)
	}
	// An older githints wrote a different body under the same name.
	write([]byte("---\nname: githints\ndescription: old\n---\n\nold text\n"))
	if got := state(); got != SkillStale {
		t.Errorf("older skill: %v, want stale", got)
	}
	// Someone else's file at that path is never ours to rewrite.
	for _, foreign := range []string{
		"# my own notes about githints\n",
		"---\nname: githints-extra\n---\n",
		"---\ndescription: x\n---\nname: githints\n",
	} {
		write([]byte(foreign))
		if got := state(); got != SkillForeign {
			t.Errorf("%q: %v, want foreign", foreign, got)
		}
	}
}

// A committed link in the skills path must not redirect the write: the same
// rule as every write into .githints/.
func TestWriteSkillRefusesLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need Developer Mode on Windows")
	}
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, ".claude", "skills")); err != nil {
		t.Fatal(err)
	}
	err := WriteSkill(root, SkillFile(filepath.Join(".claude", "skills")))
	if err == nil || !strings.Contains(err.Error(), "link") {
		t.Fatalf("WriteSkill through a link: err = %v, want a refusal", err)
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Errorf("wrote outside the repository: %v", entries)
	}
}
