cat >pager/page.go <<'GO'
package pager

func Page(items []int, n, size int) []int {
	start := (n - 1) * size
	if start < 0 || start >= len(items) {
		return nil
	}
	end := min(start+size, len(items))
	return items[start:end]
}
GO
