package mcpcfg

import (
	"github.com/cjrdz/githints/internal/managed"
)

// SkillCopy is the githints skill file in one client skills directory.
type SkillCopy struct {
	Rel     string   // repository-relative SKILL.md path
	Clients []string // clients that read it
	State   managed.SkillState
}

// SkillDirs lists every client skills directory once, in table order, with
// the clients that read it. Clients sharing a directory (.agents/skills) get
// one copy.
func SkillDirs(clients []Client) (dirs []string, readers map[string][]string) {
	readers = map[string][]string{}
	for _, c := range clients {
		if c.skillsDir == "" {
			continue
		}
		if _, seen := readers[c.skillsDir]; !seen {
			dirs = append(dirs, c.skillsDir)
		}
		readers[c.skillsDir] = append(readers[c.skillsDir], c.name)
	}
	return dirs, readers
}

// SkillCopies reports the state of the githints skill in each directory the
// given clients read. doctor, upgrade and setup all judge a copy here, against
// the skill this binary embeds.
func SkillCopies(root string, clients []Client) ([]SkillCopy, error) {
	dirs, readers := SkillDirs(clients)
	out := make([]SkillCopy, 0, len(dirs))
	for _, d := range dirs {
		rel := managed.SkillFile(d)
		st, err := managed.SkillStateAt(root, rel)
		if err != nil {
			return nil, err
		}
		out = append(out, SkillCopy{Rel: rel, Clients: readers[d], State: st})
	}
	return out, nil
}

// InstalledSkills is SkillCopies over every client, keeping the copies that
// exist: the ones doctor checks and upgrade refreshes.
func InstalledSkills(root string) ([]SkillCopy, error) {
	all, err := SkillCopies(root, clientList)
	if err != nil {
		return nil, err
	}
	var out []SkillCopy
	for _, c := range all {
		if c.State != managed.SkillAbsent {
			out = append(out, c)
		}
	}
	return out, nil
}
