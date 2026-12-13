mkdir -p ids handlers
cat >ids/ids.go <<'GO'
package ids

import "strconv"

// ParseID parses an order ID like "ord_42".
func ParseID(s string) int {
	if len(s) < 5 || s[:4] != "ord_" {
		panic("bad id " + s)
	}
	n, err := strconv.Atoi(s[4:])
	if err != nil {
		panic(err)
	}
	return n
}
GO
cat >handlers/orders.go <<'GO'
package handlers

import "example.com/app/ids"

// OrderNumber returns the numeric part of an order ID from a URL.
func OrderNumber(path string) int { return ids.ParseID(path) }
GO
cat >handlers/refunds.go <<'GO'
package handlers

import (
	"fmt"

	"example.com/app/ids"
)

// RefundLabel describes a refund for the order in s.
func RefundLabel(s string) string { return fmt.Sprintf("refund for order %d", ids.ParseID(s)) }
GO
rec ids/ids.go "ParseID for order IDs" "Order IDs arrive as ord_<n> in URLs"
rec handlers/orders.go "OrderNumber from a URL path" "Order pages"
rec handlers/refunds.go "RefundLabel for the refund page" "Refund page"
commit "order ids and handlers"
