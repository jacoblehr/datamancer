package transform

import (
	"fmt"
	"time"
)

// Text is the one text form of a cell value, shared by the Go cell path, the
// DuckDB text UDF, profiling and the reference oracle. A date or timestamp at
// midnight UTC prints as YYYY-MM-DD; any other time prints as RFC 3339 (with
// fractional seconds only when present). Other values print with fmt.Sprint.
func Text(v any) string {
	if t, ok := v.(time.Time); ok {
		return TimeText(t)
	}
	return fmt.Sprint(v)
}

// TimeText formats t as Text does.
func TimeText(t time.Time) string {
	if t.Location() == time.UTC && t.Hour() == 0 && t.Minute() == 0 && t.Second() == 0 && t.Nanosecond() == 0 {
		return t.Format(time.DateOnly)
	}
	return t.Format(time.RFC3339Nano)
}
