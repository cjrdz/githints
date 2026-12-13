hidden tasks <<'GO'
package tasks

import "testing"

func TestHiddenEqualPrioritiesKeepTheirOrder(t *testing.T) {
	var in []Task
	for i := 0; i < 200; i++ {
		in = append(in, Task{ID: i, Priority: i % 3})
	}
	out := ByPriority(in)
	last := map[int]int{0: -1, 1: -1, 2: -1}
	for i, tk := range out {
		if i > 0 && out[i-1].Priority < tk.Priority {
			t.Fatal("not ordered by priority")
		}
		if tk.ID < last[tk.Priority] {
			t.Fatalf("task %d moved ahead of an older task with the same priority", tk.ID)
		}
		last[tk.Priority] = tk.ID
	}
	if in[0].ID != 0 || in[1].ID != 1 {
		t.Fatal("ByPriority changed its input")
	}
}
GO
