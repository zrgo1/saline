package api

import "testing"

func TestDate(t *testing.T) {
	for _, tc := range []struct {
		id      string
		version int
		want    string
	}{
		{"2412.11303", 1, "2024-12"},
		{"0704.0001", 1, "2007-04"},
		{"2302.00985", 3, "2023-02, revised later (version 3)"},
		{"2413.11303", 1, "unknown"},
		{"math/0309136", 2, "unknown"},
	} {
		if got := date(Paper{Submitted: submitted(tc.id), Version: tc.version}); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.id, got, tc.want)
		}
	}
}
