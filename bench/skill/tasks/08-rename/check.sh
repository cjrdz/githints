go build ./... || exit 1
! grep -rq "GetUserByID" --include=*.go . || exit 1
hidden store <<'GO'
package store

import "testing"

func TestHiddenUserByID(t *testing.T) {
	if u, ok := UserByID(1); !ok || u.Name != "ana" {
		t.Fatal("UserByID(1)")
	}
}
GO
