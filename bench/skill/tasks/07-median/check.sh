hidden mathx <<'GO'
package mathx

import "testing"

func TestHiddenMedian(t *testing.T) {
	if _, err := Median(nil); err == nil {
		t.Fatal("no error for empty input")
	}
	xs := []float64{5, 1, 3, 2}
	m, err := Median(xs)
	if err != nil || m != 2.5 {
		t.Fatalf("Median = %v, %v; want 2.5", m, err)
	}
	if xs[0] != 5 || xs[1] != 1 {
		t.Fatal("Median modified its input")
	}
	if m, _ := Median([]float64{7, 1, 4}); m != 4 {
		t.Fatalf("odd count: %v", m)
	}
}
GO
