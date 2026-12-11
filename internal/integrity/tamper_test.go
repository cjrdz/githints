package integrity

import (
	"encoding/binary"
	"strings"
	"testing"

	"github.com/cjrdz/githints/internal/store"
)

// signedFields lists every stored column of a row that the chain protects,
// as the bytes an attacker with write access to store.db could change. The
// columns left out are unsigned by design: id and created_at are SQLite's,
// and commit_hash is stamped after signing (see hmacPayload); the per-commit
// anchor binds those. Add a column here when it joins the HMAC payload.
var signedFields = []string{
	"file_path", "branch", "source", "summary", "reason", "diff_stat",
	"diff_hash", "agent_id", "recorded_at", "clock_tamper_warning", "kind",
	"target_id", "target_diff_hash", "outcome", "candidate_tree",
	"base_commit", "verdict", "hmac", "prev_hmac",
}

// flipByte changes one byte of one signed column of c: byte off (modulo the
// column's length) is XORed with x. Integers are changed in their 8-byte
// big-endian form and the boolean is negated. It reports false when the
// column is empty, so there is no byte to change.
func flipByte(c *store.Change, field string, off int, x byte) bool {
	flipString := func(s *string) bool {
		if *s == "" {
			return false
		}
		b := []byte(*s)
		b[off%len(b)] ^= x
		*s = string(b)
		return true
	}
	flipInt := func(v *int64) bool {
		var b [8]byte
		binary.BigEndian.PutUint64(b[:], uint64(*v))
		b[off%8] ^= x
		*v = int64(binary.BigEndian.Uint64(b[:]))
		return true
	}
	switch field {
	case "file_path":
		return flipString(&c.FilePath)
	case "branch":
		return flipString(&c.Branch)
	case "source":
		return flipString(&c.Source)
	case "summary":
		return flipString(&c.Summary)
	case "reason":
		return flipString(&c.Reason)
	case "diff_stat":
		return flipString(&c.DiffStat)
	case "diff_hash":
		return flipString(&c.DiffHash)
	case "agent_id":
		return flipString(&c.AgentID)
	case "recorded_at":
		return flipInt(&c.RecordedAt)
	case "clock_tamper_warning":
		c.ClockTamperWarning = !c.ClockTamperWarning
		return true
	case "kind":
		return flipString(&c.Kind)
	case "target_id":
		return flipInt(&c.TargetID)
	case "target_diff_hash":
		return flipString(&c.TargetDiffHash)
	case "outcome":
		return flipString(&c.OutcomeState)
	case "candidate_tree":
		return flipString(&c.CandidateTree)
	case "base_commit":
		return flipString(&c.BaseCommit)
	case "verdict":
		return flipString(&c.Verdict)
	case "hmac":
		return flipString(&c.HMAC)
	case "prev_hmac":
		return flipString(&c.PrevHMAC)
	}
	panic("flipByte: unknown field " + field)
}

// tamperChain builds a signed chain with one row of each kind, every signed
// column filled. text goes into the free-text columns, so the fuzzer chooses
// what an agent, a branch name or a git path put there; it passes through
// store.ValidUTF8 as every writer's row does before signing.
func tamperChain(t *testing.T, key []byte, text string) []store.Change {
	t.Helper()
	rows := []store.Change{
		{
			ID: 1, FilePath: "internal/naïve/" + text + ".go", Branch: "feat/" + text,
			Source: "agent", Summary: "Summary: " + text, Reason: "Reason: " + text,
			DiffStat: "+3 -1", DiffHash: "9f2c", AgentID: "client:" + text,
			RecordedAt: 1_700_000_000, Kind: store.KindChange,
		},
		{
			ID: 2, Source: "agent", Reason: "Note: " + text, AgentID: "client:x",
			RecordedAt: 1_700_000_100, ClockTamperWarning: true,
			Kind: store.KindOutcome, TargetID: 1, TargetDiffHash: "9f2c", OutcomeState: "failed",
		},
		{
			ID: 3, Branch: "main", Source: "agent", Summary: "approved; risk high",
			Reason: "Findings: " + text, AgentID: "reviewer", RecordedAt: 1_700_000_200,
			Kind: store.KindReview, CandidateTree: "4b825dc6", BaseCommit: "e69de29b", Verdict: "approved",
		},
	}
	for i := range rows {
		rows[i] = store.ValidUTF8(rows[i])
		if i > 0 {
			rows[i].PrevHMAC = rows[i-1].HMAC
		}
		rows[i].HMAC = mustHMAC(t, key, rows[i])
	}
	if errs := VerifyChain(key, rows); len(errs) != 0 {
		t.Fatalf("the untouched chain does not verify: %+v", errs)
	}
	return rows
}

// FuzzVerifyChainDetectsAnyByteChange is the property the chain exists for:
// change any one byte of any signed column of any row, and VerifyChain says
// so. Fuzzing the row text found the first exception: encoding/json writes
// every invalid UTF-8 byte as �, so swapping one invalid byte for
// another left the HMAC unchanged (store.ValidUTF8, ProblemInvalidUTF8).
func FuzzVerifyChainDetectsAnyByteChange(f *testing.F) {
	for i := range signedFields {
		for row := range 3 {
			f.Add("plain", uint8(row), uint8(i), uint16(0), byte(1))
		}
	}
	f.Add("x\x80y", uint8(0), uint8(0), uint16(16), byte(1)) // invalid UTF-8 in the path
	f.Add("x\x80y", uint8(0), uint8(1), uint16(6), byte(1))  // and in the branch
	f.Add("é", uint8(0), uint8(3), uint16(10), byte(0x40))   // a multi-byte rune made invalid
	f.Add("<&>\\\"", uint8(2), uint8(4), uint16(11), byte(2))

	key := DeriveKey(make([]byte, saltSize), "fuzz@example.com")
	f.Fuzz(func(t *testing.T, text string, row, field uint8, off uint16, x byte) {
		if x == 0 || len(text) > 256 {
			t.Skip()
		}
		rows := tamperChain(t, key, text)
		r := int(row) % len(rows)
		name := signedFields[int(field)%len(signedFields)]
		before := rows[r]
		if !flipByte(&rows[r], name, int(off), x) {
			t.Skip() // this kind of row leaves the column empty
		}
		if errs := VerifyChain(key, rows); len(errs) == 0 {
			t.Fatalf("changing one byte of %s in row %d went undetected:\nbefore %+v\nafter  %+v",
				name, rows[r].ID, before, rows[r])
		}
	})
}

// TestInvalidUTF8IsRepairedBeforeSigning pins the collision the fuzz test
// found and both halves of the fix.
func TestInvalidUTF8IsRepairedBeforeSigning(t *testing.T) {
	key := DeriveKey(make([]byte, saltSize), "t@example.com")
	a := store.Change{ID: 1, Source: "agent", Summary: "s", Branch: "x\x80"}
	b := a
	b.Branch = "x\x81"
	ha, hb := mustHMAC(t, key, a), mustHMAC(t, key, b)
	if ha != hb {
		t.Skip("encoding/json now tells invalid bytes apart; store.ValidUTF8 may no longer be needed")
	}

	// A row that holds invalid UTF-8 is reported even though it recomputes.
	a.HMAC = ha
	errs := VerifyChain(key, []store.Change{a})
	if len(errs) != 1 || !strings.HasPrefix(errs[0].Problem, ProblemInvalidUTF8) || !strings.Contains(errs[0].Problem, "branch") {
		t.Fatalf("VerifyChain on a row with an invalid byte = %+v, want one %q problem naming the branch", errs, ProblemInvalidUTF8)
	}

	// After ValidUTF8 the row is clean, and the bytes that were invalid are
	// now a rune the HMAC covers.
	c := store.ValidUTF8(store.Change{ID: 1, Source: "agent", Summary: "s", Branch: "x\x80"})
	if c.Branch != "x�" {
		t.Fatalf("ValidUTF8 branch = %q, want %q", c.Branch, "x�")
	}
	c.HMAC = mustHMAC(t, key, c)
	if errs := VerifyChain(key, []store.Change{c}); len(errs) != 0 {
		t.Fatalf("repaired row does not verify: %+v", errs)
	}
}
