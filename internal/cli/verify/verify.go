// Package verify implements the verify CLI command.
package verify

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/cjrdz/githints/internal/cli/core"
	"github.com/cjrdz/githints/internal/gitutil"
	"github.com/cjrdz/githints/internal/hint"
	"github.com/cjrdz/githints/internal/integrity"
	"github.com/cjrdz/githints/internal/recorder"
	"github.com/cjrdz/githints/internal/store"
	"github.com/cjrdz/githints/internal/textsafe"
)

// Run checks the integrity of the change log: HMAC chain, monotonic
// recorded_at timestamps, that the rendered markdown files match the
// database, the Merkle anchors and the review receipts. With
// -require-recorded=RANGE it also fails when a commit in that range has no
// file an agent described.
func Run(args []string) error {
	fs := flag.NewFlagSet("verify", flag.ExitOnError)
	requireRecorded := fs.String("require-recorded", "", "also fail when a commit in this revision range (origin/main..HEAD) has no file an agent described")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("verify takes no arguments, got %q", fs.Arg(0))
	}

	root, st, err := core.OpenInitialized()
	if err != nil {
		return err
	}
	defer st.Close()

	key, err := integrity.KeyFromRepo(root)
	if err != nil {
		return fmt.Errorf("integrity key: %w", err)
	}

	rows, err := st.AllChanges()
	if err != nil {
		return fmt.Errorf("load changes: %w", err)
	}

	kinds := map[string]int{}
	for _, c := range rows {
		kinds[c.Kind]++
	}
	fmt.Printf("changes: %d\n", kinds[store.KindChange])
	if n := kinds[store.KindOutcome]; n > 0 {
		fmt.Printf("outcomes: %d\n", n)
	}
	if n := kinds[store.KindReview]; n > 0 {
		fmt.Printf("review receipts: %d\n", n)
	}

	chainErrs := integrity.VerifyChain(key, rows)
	if len(chainErrs) == 0 {
		fmt.Println("hmac chain: OK")
	} else {
		fmt.Printf("hmac chain: %d problem(s)\n", len(chainErrs))
		for _, e := range chainErrs {
			fmt.Printf("  row %d: %s\n", e.ID, textsafe.OneLine(e.Problem))
		}
	}
	if hint := core.KeyChangedHint(rows, chainErrs); hint != "" {
		fmt.Println(hint)
	}

	clockWarnings := 0
	for _, c := range rows {
		if c.ClockTamperWarning {
			clockWarnings++
		}
	}
	if clockWarnings > 0 {
		fmt.Printf("clock tamper warnings: %d row(s) flagged at write time\n", clockWarnings)
	}

	diverged, err := hint.VerifyRendered(st, root, recorder.ChangelogLimit, recorder.HistoryLimitPerFile)
	if err != nil {
		return fmt.Errorf("markdown verify: %w", err)
	}
	if len(diverged) == 0 {
		fmt.Println("rendered markdown: OK")
	} else {
		fmt.Printf("rendered markdown: %d diverged file(s)\n", len(diverged))
		for _, p := range diverged {
			// A path is the store's, and the store is only as clean as
			// whoever last wrote it.
			fmt.Printf("  - %s\n", textsafe.OneLine(p))
		}
	}

	// The HMAC chain alone cannot catch a same-user attacker: the salt is
	// readable by that user, so the whole table can be re-signed. The anchors
	// in refs/notes/githints are the external check, and nothing read them
	// back until now.
	notes, err := gitutil.ReadNotes("refs/notes/githints")
	if err != nil {
		return fmt.Errorf("read anchor notes: %w", err)
	}
	anchors := integrity.VerifyAnchors(rows, notes)
	switch {
	case anchors.Notes == 0:
		fmt.Println("merkle anchors: none found (nothing committed yet, or refs/notes/githints was not fetched)")
	case len(anchors.Problems) == 0:
		fmt.Printf("merkle anchors: OK (%d note(s) checked)\n", anchors.Checked)
	default:
		fmt.Printf("merkle anchors: %d problem(s)\n", len(anchors.Problems))
		for _, p := range anchors.Problems {
			fmt.Printf("  - %s\n", textsafe.OneLine(p))
		}
	}
	if n := len(anchors.Unanchored); n > 0 {
		fmt.Printf("unanchored commits: %d (rows exist but no note; the note write failed or was removed)\n", n)
	}
	if anchors.Unanchorable > 0 {
		fmt.Printf("rows after the newest anchor: %d (anchored at the next commit)\n", anchors.Unanchorable)
	}

	reviewProblems, err := integrity.VerifyReviews(rows)
	if err != nil {
		return fmt.Errorf("check review receipts: %w", err)
	}
	if len(reviewProblems) > 0 {
		fmt.Printf("review receipts: %d problem(s)\n", len(reviewProblems))
		for _, p := range reviewProblems {
			fmt.Printf("  - %s\n", textsafe.OneLine(p))
		}
	}

	unrecorded := 0
	if *requireRecorded != "" {
		if unrecorded, err = checkRecorded(st, *requireRecorded); err != nil {
			return err
		}
	}

	if len(chainErrs) > 0 || len(diverged) > 0 || clockWarnings > 0 || len(anchors.Problems) > 0 || len(reviewProblems) > 0 || unrecorded > 0 {
		return core.ErrVerifyFailed
	}

	if err := st.MetaSet("last_verify_at", fmt.Sprintf("%d", time.Now().Unix())); err != nil {
		fmt.Fprintf(os.Stderr, "githints: could not persist last_verify_at: %v\n", err)
	}
	return nil
}

// maxRewriteCandidates bounds how many earlier commits checkRecorded compares
// with one commit no agent described, each costing two git processes.
const maxRewriteCandidates = 20

// checkRecorded prints, for each commit in rng, whether an agent described
// any file it changed, and returns how many commits no agent described. A
// commit counts as described when one agent or llm change row names it; the
// files an agent skips on purpose (lockfiles, generated code) do not fail it.
// A commit that changed nothing outside .githints/ is not counted, and a bot's
// commit (Dependabot, made on GitHub without the hooks) is skipped.
//
// An amended, rebased or cherry-picked commit gets only the rows the hook
// writes for it: the agent's rows stay with the commit they were made for.
// So a commit no agent described counts as described when an earlier commit
// an agent described, touching the same files, has the same patch-id. A
// squash has a new patch-id and is not matched.
//
// commit_hash is outside the HMAC, so this checks how the work was recorded,
// not the log's integrity.
func checkRecorded(st *store.Store, rng string) (int, error) {
	commits, err := gitutil.CommitsInRange(rng)
	if err != nil {
		return 0, err
	}
	var problems []string
	checked, rewritten, bots := 0, 0, 0
	for _, c := range commits {
		if strings.HasSuffix(c.AuthorEmail, "[bot]@users.noreply.github.com") {
			bots++
			continue
		}
		rows, err := st.ChangesForCommit(c.Hash)
		if err != nil {
			return 0, fmt.Errorf("changes for %s: %w", gitutil.ShortHash(c.Hash), err)
		}
		var hookFiles []string
		described := false
		for _, r := range rows {
			if r.Kind != store.KindChange {
				continue
			}
			if r.Source == "agent" || r.Source == "llm" {
				described = true
				break
			}
			hookFiles = append(hookFiles, r.FilePath)
		}
		if described {
			checked++
			continue
		}
		files := hookFiles
		why := fmt.Sprintf("only the commit hook noticed it (%d file(s))", len(hookFiles))
		if len(hookFiles) == 0 {
			if files, err = gitutil.ChangedFiles(c.Hash); err != nil {
				return 0, fmt.Errorf("files of %s: %w", gitutil.ShortHash(c.Hash), err)
			}
			if !changesOutsideGithints(files) {
				continue
			}
			why = "no githints rows (made without the hooks)"
		}
		checked++
		if rewrittenFrom(st, c.Hash, files) {
			rewritten++
			continue
		}
		problems = append(problems, fmt.Sprintf("%s %s: %s", gitutil.ShortHash(c.Hash), textsafe.OneLine(c.Subject), why))
	}

	var notes []string
	if rewritten > 0 {
		notes = append(notes, fmt.Sprintf("%d matched to the commit they were rewritten from", rewritten))
	}
	if bots > 0 {
		notes = append(notes, fmt.Sprintf("%d bot commit(s) skipped", bots))
	}
	note := ""
	if len(notes) > 0 {
		note = "; " + strings.Join(notes, ", ")
	}
	if len(problems) == 0 {
		fmt.Printf("recorded commits: OK (%d in %s, each with a file an agent described%s)\n", checked, textsafe.OneLine(rng), note)
		return 0, nil
	}
	fmt.Printf("recorded commits: %d of %d in %s with no file an agent described%s\n", len(problems), checked, textsafe.OneLine(rng), note)
	for _, p := range problems {
		fmt.Printf("  - %s\n", p)
	}
	return len(problems), nil
}

// rewrittenFrom looks for an earlier commit an agent described, touching any
// of files, with the same patch-id as hash. Any git failure (a candidate
// pruned by gc, a diff too large) is "no match": the commit is then reported,
// which is the safe side.
func rewrittenFrom(st *store.Store, hash string, files []string) bool {
	if len(files) > 500 {
		files = files[:500] // stays far under SQLite's variable limit
	}
	candidates, err := st.AgentCommitsTouching(files, hash, maxRewriteCandidates)
	if err != nil || len(candidates) == 0 {
		return false
	}
	id, err := gitutil.PatchID(hash)
	if err != nil {
		return false
	}
	for _, cand := range candidates {
		if other, err := gitutil.PatchID(cand); err == nil && other == id {
			return true
		}
	}
	return false
}

// changesOutsideGithints reports whether any of files is outside .githints/,
// whose contents githints writes itself and never records.
func changesOutsideGithints(files []string) bool {
	for _, f := range files {
		if f != "" && !strings.HasPrefix(f, ".githints/") {
			return true
		}
	}
	return false
}
