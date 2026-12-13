package managed

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/cjrdz/githints/internal/safefs"
	"github.com/cjrdz/githints/skills"
)

// SkillState is how an installed SKILL.md compares with the one this binary
// embeds.
type SkillState int

const (
	SkillAbsent  SkillState = iota // no file there
	SkillCurrent                   // identical to the embedded skill (line endings aside)
	SkillStale                     // githints' skill, from another version
	SkillForeign                   // a file githints did not write; left alone
)

// maxSkillBytes caps the read of an installed SKILL.md, a file a clone can
// carry.
const maxSkillBytes = 256 << 10

// SkillFile is the repository-relative path of the githints skill inside a
// client's skills directory (".claude/skills" -> ".claude/skills/githints/SKILL.md").
func SkillFile(skillsDir string) string {
	return filepath.Join(skillsDir, skills.Name, "SKILL.md")
}

// SkillStateAt compares the SKILL.md at rel under root with the embedded one.
// A file counts as githints' own when its front matter names the githints
// skill; anything else at that path is SkillForeign and is never rewritten.
// The read goes through an os.Root on root, so a link cannot point it
// outside the repository.
func SkillStateAt(root, rel string) (SkillState, error) {
	data, err := safefs.ReadRepoFile(root, rel, maxSkillBytes)
	if errors.Is(err, fs.ErrNotExist) {
		return SkillAbsent, nil
	}
	if err != nil {
		return SkillAbsent, err
	}
	norm := func(b []byte) []byte { return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")) }
	switch {
	case bytes.Equal(norm(data), norm(skills.Githints)):
		return SkillCurrent, nil
	case isGithintsSkill(norm(data)):
		return SkillStale, nil
	}
	return SkillForeign, nil
}

// isGithintsSkill reports whether data's front matter names the githints
// skill: a first line "---" and a "name: githints" line before the closing
// "---".
func isGithintsSkill(data []byte) bool {
	lines := bytes.Split(data, []byte("\n"))
	if len(lines) == 0 || string(bytes.TrimSpace(lines[0])) != "---" {
		return false
	}
	for _, l := range lines[1:] {
		l = bytes.TrimSpace(l)
		if string(l) == "---" {
			return false
		}
		if string(l) == "name: "+skills.Name {
			return true
		}
	}
	return false
}

// WriteSkill writes the embedded skill to rel under root through an os.Root,
// refusing a link anywhere on the way, the same way githints writes inside
// .githints/.
func WriteSkill(root, rel string) error {
	r, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer r.Close()
	return safefs.WriteFileIn(r, rel, skills.Githints, 0o755, 0o644)
}
