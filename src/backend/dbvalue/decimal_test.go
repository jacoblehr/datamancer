package dbvalue

import (
	"math/big"
	"testing"

	duckdbdriver "github.com/marcboeker/go-duckdb"
)

func TestDecimalTextKeepsScale(t *testing.T) {
	for _, c := range []struct {
		value int64
		scale uint8
		want  string
	}{{1010, 2, "10.10"}, {-5, 2, "-0.05"}, {0, 2, "0.00"}, {0, 0, "0"}, {123, 0, "123"}, {-1234500, 3, "-1234.500"}, {7, 1, "0.7"}} {
		got := DecimalText(duckdbdriver.Decimal{Width: 18, Scale: c.scale, Value: big.NewInt(c.value)})
		if got != c.want {
			t.Errorf("%d scale %d: got %q, want %q", c.value, c.scale, got, c.want)
		}
	}
}
