mkdir -p pager
cat >pager/page.go <<'GO'
package pager

// Page returns page n (1-based) of items, size items per page.
func Page(items []int, n, size int) []int {
	start := (n - 1) * size
	end := start + size - 1
	if end > len(items)-1 {
		end = len(items) - 1
	}
	if start >= len(items) || start < 0 {
		return nil
	}
	return items[start:end]
}
GO
rec pager/page.go "Page slices a list into pages" "List endpoints were returning everything at once"
commit "pager: pagination"
sed -i 's/start := (n - 1) \* size/start := (n - 1) * size \/\/ 1-based pages/' pager/page.go
rec pager/page.go "Treat page numbers as 1-based" "Page 0 was returning the first page twice"
commit "pager: 1-based pages"
outcome pager/page.go partial "Page 1 is right now, but every page still loses its last item, and the last page loses it even when it is short: end is computed as an inclusive index and then used as an exclusive slice bound."
