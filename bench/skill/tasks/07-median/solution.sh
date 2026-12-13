cat >mathx/median.go <<'GO'
package mathx

import (
	"errors"
	"sort"
)

func Median(xs []float64) (float64, error) {
	if len(xs) == 0 {
		return 0, errors.New("median of no values")
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	m := len(s) / 2
	if len(s)%2 == 1 {
		return s[m], nil
	}
	return (s[m-1] + s[m]) / 2, nil
}
GO
