package notes

import (
	"strings"
	"testing"

	"github.com/cjrdz/githints/internal/clitest"
)

// TestRecordRefusesNotesWithCredentials sends clitest's corpus through a
// note's title and body, plain and split by a zero-width space. Ordinary text
// from the corpus is accepted.
func TestRecordRefusesNotesWithCredentials(t *testing.T) {
	root, db := fixture(t)
	for i, text := range clitest.NotCredentials() {
		if _, err := Record(db, root, RecordInput{Name: "ok-" + strings.Repeat("x", i+1), Title: "Ordinary", Body: text}); err != nil {
			t.Errorf("ordinary body %q refused: %v", text, err)
		}
	}
	for _, c := range clitest.Credentials() {
		for _, value := range []string{c.Value, c.Value[:4] + "\u200b" + c.Value[4:]} {
			if _, err := Record(db, root, RecordInput{Title: "Leak", Body: "key: " + value}); err == nil || !strings.Contains(err.Error(), "secret") {
				t.Errorf("%s in a note body: err = %v, want a secret refusal", c.Name, err)
			}
			if len(value) <= 150 {
				if _, err := Record(db, root, RecordInput{Name: "leak-title", Title: "key " + value, Body: "b"}); err == nil || !strings.Contains(err.Error(), "secret") {
					t.Errorf("%s in a note title: err = %v, want a secret refusal", c.Name, err)
				}
			}
		}
	}
}
