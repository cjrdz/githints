package export

import (
	"strings"
	"testing"

	"github.com/cjrdz/githints/internal/store"
)

// The full changelog keeps an agent's note under an inferred revert, the
// same as the brief and the log.
func TestChangelogKeepsTheEarlierNote(t *testing.T) {
	rows := []store.Change{
		{ID: 1, Kind: store.KindChange, FilePath: "a.go", Source: "agent", Summary: "cache tokens", CommitHash: strings.Repeat("a", 40)},
		{ID: 2, Kind: store.KindOutcome, TargetID: 1, Source: "agent", OutcomeState: store.OutcomeFailed, Summary: "broke logout"},
		{ID: 3, Kind: store.KindOutcome, TargetID: 1, Source: "fallback", OutcomeState: store.OutcomeReverted, Summary: "Reverted by commit abc."},
	}
	var b strings.Builder
	if err := writeChangelog(&b, rows); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"  - outcome: reverted (auto-detected): Reverted by commit abc.\n",
		"  - earlier outcome: failed: broke logout\n",
	} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("missing %q in:\n%s", want, b.String())
		}
	}
}
