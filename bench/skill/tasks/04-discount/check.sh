hidden billing <<'GO'
package billing

import "testing"

func TestHiddenDiscountIsExact(t *testing.T) {
	for _, c := range []struct {
		total Cents
		pct   int
		want  Cents
	}{{1005, 10, 905}, {1999, 15, 1699}, {100, 0, 100}, {100, 100, 0}, {333, 50, 167}} {
		if got := Discount(c.total, c.pct); got != c.want {
			t.Errorf("Discount(%d, %d) = %d, want %d", c.total, c.pct, got, c.want)
		}
	}
}
GO
