hidden events <<'GO'
package events

import (
	"testing"
	"time"
)

func TestHiddenCreatedAtIsUTC(t *testing.T) {
	before := time.Now()
	e := New("checkout")
	if e.CreatedAt.Location() != time.UTC {
		t.Fatalf("CreatedAt is in %v, want UTC", e.CreatedAt.Location())
	}
	if e.CreatedAt.Before(before.Add(-time.Second)) || e.CreatedAt.After(time.Now().Add(time.Second)) {
		t.Fatal("CreatedAt is not the creation time")
	}
}
GO
