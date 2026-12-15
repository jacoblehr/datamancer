// Package dbvalue formats DuckDB driver values for display and export.
package dbvalue

import (
	"strings"

	duckdbdriver "github.com/marcboeker/go-duckdb"
)

// DecimalText prints a DECIMAL with exactly its scale's fractional digits
// (DECIMAL(10,2) 10.1 prints "10.10"). The driver's String method trims
// trailing zeros, which would change money columns' text.
func DecimalText(d duckdbdriver.Decimal) string {
	if d.Value == nil {
		return "0"
	}
	digits := d.Value.String()
	sign := ""
	if strings.HasPrefix(digits, "-") {
		sign, digits = "-", digits[1:]
	}
	scale := int(d.Scale)
	if scale == 0 {
		return sign + digits
	}
	if len(digits) <= scale {
		digits = strings.Repeat("0", scale-len(digits)+1) + digits
	}
	return sign + digits[:len(digits)-scale] + "." + digits[len(digits)-scale:]
}
