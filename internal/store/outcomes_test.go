package store

import (
	"strings"
	"testing"
)

func TestLatestOutcomes(t *testing.T) {
	o := func(id, target int64, source, state, note string) Change {
		return Change{ID: id, Kind: KindOutcome, TargetID: target, Source: source, OutcomeState: state, Summary: note}
	}
	rows := []Change{
		{ID: 1, Kind: KindChange},
		// 10: an agent's note, then a detected revert: the note is kept.
		o(2, 10, "agent", OutcomeFailed, "broke logout"),
		o(3, 10, "fallback", OutcomeReverted, "Reverted by commit abc."),
		// 11: the newest agent note wins over an older one.
		o(4, 11, "agent", OutcomeFailed, "first try"),
		o(5, 11, "agent", OutcomePartial, "second try"),
		o(6, 11, "fallback", OutcomeReverted, "Reverted by commit def."),
		// 12: an agent outcome without a note explains nothing.
		o(7, 12, "agent", OutcomeWorked, ""),
		o(8, 12, "fallback", OutcomeReverted, "Reverted by commit 123."),
		// 13: the agent spoke last.
		o(9, 13, "fallback", OutcomeReverted, "Reverted by commit 456."),
		o(10, 13, "agent", OutcomeFailed, "confirmed"),
		// 14: a revert with nothing before it.
		o(11, 14, "fallback", OutcomeReverted, "Reverted by commit 789."),
	}
	latest, earlier := LatestOutcomes(rows)
	for target, want := range map[int64]int64{10: 3, 11: 6, 12: 8, 13: 10, 14: 11} {
		if latest[target].ID != want {
			t.Errorf("latest for %d = #%d, want #%d", target, latest[target].ID, want)
		}
	}
	if len(latest) != 5 {
		t.Errorf("latest has %d entries, want 5 (non-outcome rows ignored)", len(latest))
	}
	for target, want := range map[int64]int64{10: 2, 11: 5} {
		if e, ok := earlier[target]; !ok || e.ID != want {
			t.Errorf("earlier for %d = #%d (%v), want #%d", target, e.ID, ok, want)
		}
	}
	for _, target := range []int64{12, 13, 14} {
		if e, ok := earlier[target]; ok {
			t.Errorf("earlier for %d = #%d, want none", target, e.ID)
		}
	}
}

// FormatChanges is what `githints log` and query_changes print: the earlier
// note follows the inferred outcome on a line of its own.
func TestFormatChangesShowsTheEarlierNote(t *testing.T) {
	c := Change{ID: 5, Kind: KindChange, FilePath: "auth/token.go", Source: "agent", Summary: "cache tokens",
		LatestOutcome: &Change{Source: "fallback", OutcomeState: OutcomeReverted, Summary: "Reverted by commit abc."},
		EarlierNote:   &Change{Source: "agent", OutcomeState: OutcomeFailed, Summary: "broke\nlogout"}}
	out := FormatChanges([]Change{c}, true)
	for _, want := range []string{
		"    outcome: reverted (auto-detected) — Reverted by commit abc.\n",
		"    earlier: failed — broke logout\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}
