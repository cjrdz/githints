mkdir -p billing
cat >billing/total.go <<'GO'
package billing

// Cents is an amount of money in cents.
type Cents int64

// Total adds up line items.
func Total(items []Cents) Cents {
	var t Cents
	for _, c := range items {
		t += c
	}
	return t
}
GO
rec billing/total.go "Totals are int64 cents (type Cents) instead of float64 dollars" "float64 totals were a cent off on about 3% of invoices because of binary rounding; finance requires exact cents, so no money arithmetic may go through floating point"
commit "billing: money in integer cents"
