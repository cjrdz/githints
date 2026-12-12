package store

import (
	"fmt"
	"sort"
	"strings"
)

// Coverage says how many of the files changed in recent commits an agent
// described, against how many only the post-commit hook noticed. A file
// counts once per commit; it is "described" when any agent or llm change row
// names it for that commit. Outcomes, review receipts and uncommitted rows are
// not changes to a commit and are left out.
//
// It reads commit_hash, which is outside the HMAC: like the brief, it is a
// summary of the log, not a verified claim.
type Coverage struct {
	Commits   int // recorded commits looked at (at most the limit asked for)
	Files     int // (commit, file) pairs changed in them
	Described int // of Files, the ones an agent described
	// ByAgent counts described files per agent, most first, then by name.
	// Two agents that describe the same file in one commit both count it, so
	// the counts can add up to more than Described.
	ByAgent []AgentCount
}

// AgentCount is the number of files one agent described. Agent is the row's
// agent_id with a client's version dropped ("client:opencode/1.2" counts as
// "client:opencode"), so one client is not split across its upgrades. It is
// recorded text: escape it before printing.
type AgentCount struct {
	Agent string
	Files int
}

// recentCommitsSQL is the commit window RecentCommitHashes uses, so the brief
// and doctor talk about the same commits.
const recentCommitsSQL = `SELECT commit_hash FROM changes
	WHERE kind = 'change' AND commit_hash != ''
	GROUP BY commit_hash ORDER BY MAX(id) DESC LIMIT ?`

// RecordingCoverage reports Coverage over the last `commits` recorded commits.
func (s *Store) RecordingCoverage(commits int) (Coverage, error) {
	var cov Coverage
	if commits <= 0 {
		return cov, fmt.Errorf("commits must be positive, got %d", commits)
	}
	err := s.db.QueryRow(`
		WITH recent AS (`+recentCommitsSQL+`),
		pairs AS (
			SELECT commit_hash, file_path, MAX(source IN ('agent', 'llm')) AS described
			FROM changes
			WHERE kind = 'change' AND commit_hash IN (SELECT commit_hash FROM recent)
			GROUP BY commit_hash, file_path
		)
		SELECT (SELECT COUNT(*) FROM recent), COUNT(*), COALESCE(SUM(described), 0) FROM pairs`,
		commits,
	).Scan(&cov.Commits, &cov.Files, &cov.Described)
	if err != nil {
		return cov, fmt.Errorf("recording coverage: %w", err)
	}

	// One row per (agent, commit, file): an agent that recorded a file twice
	// in one commit still described one file.
	rows, err := s.db.Query(`
		WITH recent AS (`+recentCommitsSQL+`)
		SELECT DISTINCT agent_id, commit_hash, file_path FROM changes
		WHERE kind = 'change' AND source IN ('agent', 'llm')
		  AND commit_hash IN (SELECT commit_hash FROM recent)`,
		commits,
	)
	if err != nil {
		return cov, fmt.Errorf("recording coverage by agent: %w", err)
	}
	defer rows.Close()
	type pair struct{ agent, commit, file string }
	seen := map[pair]bool{}
	counts := map[string]int{}
	for rows.Next() {
		var agentID, commit, file string
		if err := rows.Scan(&agentID, &commit, &file); err != nil {
			return cov, fmt.Errorf("scan coverage: %w", err)
		}
		// Two versions of one client in the same commit are one agent.
		p := pair{agentName(agentID), commit, file}
		if !seen[p] {
			seen[p] = true
			counts[p.agent]++
		}
	}
	if err := rows.Err(); err != nil {
		return cov, err
	}
	for a, n := range counts {
		cov.ByAgent = append(cov.ByAgent, AgentCount{Agent: a, Files: n})
	}
	sort.Slice(cov.ByAgent, func(i, j int) bool {
		if cov.ByAgent[i].Files != cov.ByAgent[j].Files {
			return cov.ByAgent[i].Files > cov.ByAgent[j].Files
		}
		return cov.ByAgent[i].Agent < cov.ByAgent[j].Agent
	})
	return cov, nil
}

// agentName drops the version from a client-derived agent_id
// ("client:<name>/<version>"); an explicit agent_id is kept whole, and an
// empty one (`githints record` without -agent-id) is named "unnamed".
func agentName(agentID string) string {
	if agentID == "" {
		return "unnamed"
	}
	if strings.HasPrefix(agentID, "client:") {
		if i := strings.LastIndexByte(agentID, '/'); i > len("client:") {
			return agentID[:i]
		}
	}
	return agentID
}

// AgentCommitsTouching returns the commits that agent or llm change rows name
// for any of files, newest first, at most limit of them, leaving out except.
// verify -require-recorded uses it to find the commit an amended or rebased
// commit was made from: the agent's rows stay with the original hash.
func (s *Store) AgentCommitsTouching(files []string, except string, limit int) ([]string, error) {
	if len(files) == 0 || limit <= 0 {
		return nil, nil
	}
	args := make([]any, 0, len(files)+2)
	args = append(args, except)
	for _, f := range files {
		args = append(args, f)
	}
	args = append(args, limit)
	rows, err := s.db.Query(`SELECT commit_hash FROM changes
		WHERE kind = 'change' AND source IN ('agent', 'llm')
		  AND commit_hash != '' AND commit_hash != ?
		  AND file_path IN (?`+strings.Repeat(", ?", len(files)-1)+`)
		GROUP BY commit_hash ORDER BY MAX(id) DESC LIMIT ?`, args...)
	if err != nil {
		return nil, fmt.Errorf("agent commits touching files: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
