package recorder_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/cjrdz/githints/internal/clitest"
	"github.com/cjrdz/githints/internal/recorder"
	"github.com/cjrdz/githints/internal/store"
)

// TestRecordRefusesEveryCredential sends clitest's corpus through every text
// field of a change and an outcome, plain and split by a zero-width space
// (stripped before the scan, so it cannot hide a key). Ordinary text from the
// corpus is recorded.
func TestRecordRefusesEveryCredential(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, ".githints", "store.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()
	key := []byte("credential-corpus-key")

	for i, text := range clitest.NotCredentials() {
		in := recorder.Input{FilePath: "a.go", Summary: text, Reason: text, Source: "agent", RecordedAt: int64(1000 + i)}
		if err := recorder.Record(st, dir, key, in); err != nil {
			t.Errorf("ordinary summary %q refused: %v", text, err)
		}
	}
	target, err := st.AllChanges()
	if err != nil || len(target) == 0 {
		t.Fatalf("AllChanges: %v (%d rows)", err, len(target))
	}

	for _, c := range clitest.Credentials() {
		for _, value := range []string{c.Value, c.Value[:4] + "\u200b" + c.Value[4:]} {
			line := "leaked " + value
			for field, in := range map[string]recorder.Input{
				"summary":  {FilePath: "a.go", Summary: line, Source: "agent"},
				"reason":   {FilePath: "a.go", Summary: "s", Reason: line, Source: "agent"},
				"agent_id": {FilePath: "a.go", Summary: "s", AgentID: strings.ReplaceAll(value, "\n", ""), Source: "agent"},
			} {
				if len(in.AgentID) > recorder.MaxAgentIDLen {
					continue // refused for its length, not what this test is about
				}
				if err := recorder.Record(st, dir, key, in); err == nil || !strings.Contains(err.Error(), "secret") {
					t.Errorf("%s in %s: Record err = %v, want a secret refusal", c.Name, field, err)
				}
			}
			_, err := recorder.RecordOutcome(st, dir, key, recorder.OutcomeInput{ChangeID: target[0].ID, State: "failed", Note: line})
			if err == nil || !strings.Contains(err.Error(), "secret") {
				t.Errorf("%s in an outcome note: err = %v, want a secret refusal", c.Name, err)
			}
		}
	}
}
