// Package anchors implements `githints anchors push|fetch`: carrying the
// Merkle anchors in refs/notes/githints to and from a remote. git does not push
// notes by default, so until they are pushed the anchors protect history only
// on the machine that wrote them.
package anchors

import (
	"errors"
	"fmt"

	"github.com/cjrdz/githints/internal/cli/core"
	"github.com/cjrdz/githints/internal/gitutil"
	"github.com/cjrdz/githints/internal/store"
)

const usage = "usage: githints anchors push|fetch [REMOTE]  (default remote: origin)"

// Run dispatches `githints anchors`.
func Run(args []string) error {
	if len(args) == 0 || len(args) > 2 {
		return errors.New(usage)
	}
	remote := "origin"
	if len(args) == 2 {
		remote = args[1]
	}
	_, st, err := core.OpenInitialized()
	if err != nil {
		return err
	}
	defer st.Close()

	switch args[0] {
	case "push":
		local := gitutil.RefHash(gitutil.AnchorsRef)
		if local == "" {
			fmt.Println("no anchors yet: the post-commit hook writes one per commit")
			return nil
		}
		if err := gitutil.PushAnchors(remote); err != nil {
			return fmt.Errorf("%w\n%s", err, whyRejected(remote, local,
				fmt.Sprintf("if the remote has anchors this clone lacks, run `githints anchors fetch %s` first", remote)))
		}
		if err := st.MetaSet(store.MetaAnchorsPushed, local); err != nil {
			return err
		}
		fmt.Printf("pushed %s to %s\n", gitutil.AnchorsRef, remote)
		return nil
	case "fetch":
		if err := gitutil.FetchAnchors(remote); err != nil {
			return fmt.Errorf("%w\n%s", err, whyRejected(remote, gitutil.RefHash(gitutil.AnchorsRef),
				"fetch never overwrites local anchors; see git's message above"))
		}
		fmt.Printf("fetched %s from %s; `githints verify` checks the log against them\n", gitutil.AnchorsRef, remote)
		return nil
	}
	return errors.New(usage)
}

// whyRejected explains a push or fetch of the anchors that git refused, after
// fetching the remote's anchors into gitutil.RemoteAnchorsRef to compare them
// with local's. It never forces anything: replacing a remote's anchors is what
// githints' tamper evidence exists to notice, so that is left to the person,
// with a copy of the old ones kept. fallback is the hint when the remote's
// anchors cannot be fetched to compare.
func whyRejected(remote, local, fallback string) string {
	theirs, err := gitutil.FetchAnchorsAside(remote)
	if err != nil || theirs == "" {
		return fallback
	}
	if local == "" || gitutil.IsAncestor(local, theirs) {
		return fmt.Sprintf("%s has anchors this clone lacks: run `githints anchors fetch %s`, then push again", remote, remote)
	}
	if gitutil.IsAncestor(theirs, local) {
		return "this clone's anchors include the remote's, so the push was refused for another reason: see git's message above"
	}
	missing, total, err := gitutil.NotesOnMissingObjects(gitutil.RemoteAnchorsRef)
	if err == nil && total > 0 && missing == total {
		short := theirs
		if len(short) > 12 {
			short = short[:12]
		}
		archive := "refs/notes/githints-archive-" + short
		return fmt.Sprintf("%[1]s's anchors (%[2]d note(s), now in %[3]s) name only commits that are not in this repository: history that was rewritten, or another log. "+
			"Merging them would make `githints verify` report their rows missing. To replace them, keeping a copy on %[1]s:\n"+
			"  git push %[1]s %[3]s:%[4]s\n"+
			"  git push --force-with-lease=%[5]s:%[6]s %[1]s %[5]s:%[5]s\n"+
			"  githints anchors push",
			remote, total, gitutil.RemoteAnchorsRef, archive, gitutil.AnchorsRef, theirs)
	}
	return fmt.Sprintf("this clone and %[1]s both have anchors the other lacks; %[1]s's are now in %[2]s. Combine them, then push:\n"+
		"  git notes --ref=githints merge %[2]s\n"+
		"  githints anchors push",
		remote, gitutil.RemoteAnchorsRef)
}
