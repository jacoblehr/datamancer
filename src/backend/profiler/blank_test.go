package profiler

import (
	"testing"

	"datamancer/src/backend/domain"
)

// An identifier is reported for any blank; other columns only above 20%.
func TestBlankObservationThreshold(t *testing.T) {
	for name, identifier := range map[string]bool{
		"id": true, "customer_id": true, "Order ID": true, "customerId": true, "api_key": true,
		"notes": false, "paid": false, "monkey": false, "Android": false,
	} {
		profile := Finish("ds", 10, []ColumnSummary{{Name: name, Nulls: 1}}, 0, 0)
		reported := len(profile.Issues) == 1 && profile.Issues[0].Type == domain.IssueTypeBlankValues
		if reported != identifier {
			t.Errorf("%q with 1 blank in 10: reported = %v, want %v", name, reported, identifier)
		}
		if got := Finish("ds", 10, []ColumnSummary{{Name: name, Blanks: 3}}, 0, 0); len(got.Issues) != 1 {
			t.Errorf("%q with 3 blanks in 10: %+v", name, got.Issues)
		}
	}
}

func TestRowCountMessagesAgreeWithOne(t *testing.T) {
	for count, want := range map[int64]string{
		1: `1 row in "name" has leading/trailing whitespace`,
		2: `2 rows in "name" have leading/trailing whitespace`,
	} {
		got := Finish("ds", 10, []ColumnSummary{{Name: "name", Whitespace: count}}, 0, 0)
		if len(got.Issues) != 1 || got.Issues[0].Message != want {
			t.Errorf("%d: %+v", count, got.Issues)
		}
	}
}
