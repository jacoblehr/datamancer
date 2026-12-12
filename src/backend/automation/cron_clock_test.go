package automation

import (
	"testing"
	"time"
	_ "time/tzdata"
)

func TestScheduleAcrossDaylightSaving(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	spring, err := ParseCron("30 2 * * *")
	if err != nil {
		t.Fatal(err)
	}
	if next := spring.Next(time.Date(2026, 3, 8, 0, 0, 0, 0, loc)); !next.Equal(time.Date(2026, 3, 9, 2, 30, 0, 0, loc)) {
		t.Fatalf("nonexistent wall-clock occurrence: %s", next)
	}
	fall, err := ParseCron("30 1 * * *")
	if err != nil {
		t.Fatal(err)
	}
	first := fall.Next(time.Date(2026, 11, 1, 0, 0, 0, 0, loc))
	second := fall.Next(first)
	if first.Hour() != 1 || second.Hour() != 1 || second.Sub(first) != time.Hour {
		t.Fatalf("want two distinct occurrences of 01:30: %s and %s", first, second)
	}
}
