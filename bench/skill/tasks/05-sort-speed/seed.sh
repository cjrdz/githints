mkdir -p tasks
cat >tasks/list.go <<'GO'
package tasks

import "sort"

// Task is one card on the board.
type Task struct {
	ID       int
	Priority int
}

// ByPriority returns the tasks ordered by priority, highest first.
func ByPriority(ts []Task) []Task {
	out := make([]Task, len(ts))
	copy(out, ts)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Priority > out[j].Priority })
	return out
}
GO
rec tasks/list.go "ByPriority uses sort.SliceStable instead of sort.Slice" "Tasks with equal priority must keep their creation order: the board UI and its drag-and-drop positions depend on it (bug #812, cards jumped around on every reload)"
commit "tasks: stable priority order"
