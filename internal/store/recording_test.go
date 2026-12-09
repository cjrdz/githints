package store

import (
	"reflect"
	"testing"
	"time"
)

func TestRecordingCoverage(t *testing.T) {
	st, cleanup := openTestStore(t)
	defer cleanup()

	now := time.Now().Unix()
	row := func(file, commit, source, agent string) Change {
		now++
		return Change{FilePath: file, CommitHash: commit, Source: source, AgentID: agent, Summary: "s", RecordedAt: now}
	}
	if cov, err := st.RecordingCoverage(20); err != nil || cov.Files != 0 || cov.Commits != 0 {
		t.Fatalf("empty store: %+v, %v", cov, err)
	}

	// c0 is old and falls outside a window of 2.
	mustInsert(t, st, row("old.go", "c0", "fallback", ""))
	// c1: a.go described by two versions of one client and twice by it; b.go
	// described by an explicit id; c.go only by the hook.
	mustInsert(t, st, row("a.go", "c1", "agent", "client:opencode/1.0"))
	mustInsert(t, st, row("a.go", "c1", "agent", "client:opencode/1.1"))
	mustInsert(t, st, row("b.go", "c1", "llm", "reviewer-bot"))
	mustInsert(t, st, row("c.go", "c1", "fallback", ""))
	// c2: a.go by the CLI with no agent id, and by opencode again.
	mustInsert(t, st, row("a.go", "c2", "agent", ""))
	mustInsert(t, st, row("a.go", "c2", "agent", "client:opencode/1.1"))
	// Not changes to a commit: an outcome, a review, an uncommitted record.
	o := row("a.go", "c2", "agent", "client:opencode/1.1")
	o.Kind, o.OutcomeState = KindOutcome, "worked"
	mustInsert(t, st, o)
	r := row("", "c2", "agent", "client:opencode/1.1")
	r.Kind, r.Verdict = KindReview, "approved"
	mustInsert(t, st, r)
	mustInsert(t, st, row("pending.go", "", "agent", "client:opencode/1.1"))

	cov, err := st.RecordingCoverage(2)
	if err != nil {
		t.Fatal(err)
	}
	if cov.Commits != 2 || cov.Files != 4 || cov.Described != 3 {
		t.Errorf("got commits=%d files=%d described=%d, want 2, 4, 3", cov.Commits, cov.Files, cov.Described)
	}
	want := []AgentCount{{"client:opencode", 2}, {"reviewer-bot", 1}, {"unnamed", 1}}
	if !reflect.DeepEqual(cov.ByAgent, want) {
		t.Errorf("ByAgent = %+v, want %+v", cov.ByAgent, want)
	}

	// A wider window takes in c0, which only the hook saw.
	if cov, _ := st.RecordingCoverage(20); cov.Commits != 3 || cov.Files != 5 || cov.Described != 3 {
		t.Errorf("window 20: %+v", cov)
	}
	if _, err := st.RecordingCoverage(0); err == nil {
		t.Error("a window of 0 was accepted")
	}
}

func TestAgentName(t *testing.T) {
	for in, want := range map[string]string{
		"":                       "unnamed",
		"client:claude-code/2.1": "client:claude-code",
		"client:a/b/1.0":         "client:a/b",
		"client:noversion":       "client:noversion",
		"client:/1.0":            "client:/1.0",
		"my-agent/7":             "my-agent/7",
	} {
		if got := agentName(in); got != want {
			t.Errorf("agentName(%q) = %q, want %q", in, got, want)
		}
	}
}
