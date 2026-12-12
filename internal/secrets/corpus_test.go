package secrets_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/cjrdz/githints/internal/clitest"
	"github.com/cjrdz/githints/internal/secrets"
)

// TestCredentialCorpus runs clitest's corpus through every consumer of the
// pattern list: Scan (the recorder and notes), ScrubDiff (get_diff) and
// ScanDiff (the pre-commit hook). Every pattern must be exercised by some
// sample, so a pattern added without one fails here.
func TestCredentialCorpus(t *testing.T) {
	used := map[string]bool{}
	for _, c := range clitest.Credentials() {
		for _, line := range clitest.InContexts(c.Value) {
			p, ok := secrets.Scan(line)
			if !ok {
				t.Errorf("%s: %q not recognized", c.Name, line)
				continue
			}
			used[p] = true

			diff := codeDiff(line)
			if got := secrets.ScrubDiff(diff); strings.Contains(got, c.Value) {
				t.Errorf("%s: ScrubDiff kept %q", c.Name, line)
			}
			if f := secrets.ScanDiff(diff); len(f) != 1 || f[0].File != "app/config.go" || f[0].Line != 1 {
				t.Errorf("%s: ScanDiff(%q) = %+v, want one finding at app/config.go:1", c.Name, line, f)
			}
		}

		// A zero-width space splitting the key is removed before the
		// pre-commit scan, so it cannot hide the key.
		split := c.Value[:4] + "\u200b" + c.Value[4:]
		if f := secrets.ScanDiff(codeDiff(split)); len(f) != 1 {
			t.Errorf("%s: a zero-width space hid the key from ScanDiff", c.Name)
		}
	}
	for _, p := range secrets.ValuePatterns {
		if !used[p.String()] {
			t.Errorf("no sample in clitest.Credentials matches %s", p)
		}
	}
}

// TestNotCredentialCorpus is the other half: ordinary text passes Scan and
// survives ScrubDiff untouched in an ordinary file.
func TestNotCredentialCorpus(t *testing.T) {
	for _, text := range clitest.NotCredentials() {
		if p, ok := secrets.Scan(text); ok {
			t.Errorf("%q matched %s", text, p)
		}
		diff := codeDiff(text)
		if got := secrets.ScrubDiff(diff); got != diff {
			t.Errorf("ScrubDiff changed an ordinary line %q", text)
		}
		if f := secrets.ScanDiff(diff); len(f) != 0 {
			t.Errorf("ScanDiff flagged an ordinary line %q: %+v", text, f)
		}
	}
}

// codeDiff is a diff adding line as the first line of an ordinary file.
func codeDiff(line string) string {
	return fmt.Sprintf("diff --git a/app/config.go b/app/config.go\n"+
		"--- a/app/config.go\n+++ b/app/config.go\n@@ -0,0 +1,1 @@\n+%s\n", line)
}
