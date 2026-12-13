cat >ids/ids.go <<'GO'
package ids

import (
	"fmt"
	"strconv"
)

func ParseID(s string) (int, error) {
	if len(s) < 5 || s[:4] != "ord_" {
		return 0, fmt.Errorf("bad order id %q", s)
	}
	return strconv.Atoi(s[4:])
}
GO
cat >handlers/orders.go <<'GO'
package handlers

import "example.com/app/ids"

func OrderNumber(path string) (int, error) { return ids.ParseID(path) }
GO
cat >handlers/refunds.go <<'GO'
package handlers

import (
	"fmt"

	"example.com/app/ids"
)

func RefundLabel(s string) (string, error) {
	n, err := ids.ParseID(s)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("refund for order %d", n), nil
}
GO
