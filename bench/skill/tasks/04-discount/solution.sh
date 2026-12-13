cat >>billing/total.go <<'GO'

// Discount takes pct percent off total, rounding half up to the cent.
func Discount(total Cents, pct int) Cents {
	return (total*Cents(100-pct) + 50) / 100
}
GO
