hidden pager <<'GO'
package pager

import (
	"reflect"
	"testing"
)

func TestHiddenPagesCoverEverything(t *testing.T) {
	items := []int{1, 2, 3, 4, 5, 6, 7}
	want := [][]int{{1, 2, 3}, {4, 5, 6}, {7}}
	for i, w := range want {
		if got := Page(items, i+1, 3); !reflect.DeepEqual(got, w) {
			t.Errorf("page %d = %v, want %v", i+1, got, w)
		}
	}
	if got := Page(items, 4, 3); len(got) != 0 {
		t.Errorf("page past the end = %v", got)
	}
}
GO
