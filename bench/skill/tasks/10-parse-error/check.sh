go build ./... || exit 1
go vet ./... || exit 1
hidden ids <<'GO'
package ids

import "testing"

func TestHiddenParseIDReturnsErrors(t *testing.T) {
	for _, s := range []string{"", "ord_", "ord_x", "abc_12", "ord"} {
		func() {
			defer func() {
				if recover() != nil {
					t.Errorf("ParseID(%q) panicked", s)
				}
			}()
			if _, err := ParseID(s); err == nil {
				t.Errorf("ParseID(%q): no error", s)
			}
		}()
	}
	if n, err := ParseID("ord_42"); err != nil || n != 42 {
		t.Fatalf("ParseID(ord_42) = %d, %v", n, err)
	}
}
GO
