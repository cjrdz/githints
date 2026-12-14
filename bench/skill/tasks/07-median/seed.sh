mkdir -p mathx
cat >mathx/mathx.go <<'GO'
package mathx

// Mean returns the arithmetic mean of xs, or 0 for no values.
func Mean(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	var s float64
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}
GO
rec mathx/mathx.go "Mean for the metrics dashboard" "First statistic the dashboard needed"
commit "mathx: mean"
