package handlers

import "testing"

func TestParseCommentVote(t *testing.T) {
	cases := []struct {
		in     string
		want   int
		wantOK bool
	}{
		{"1", 1, true},
		{"up", 1, true},
		{"UP", 1, true},
		{"-1", -1, true},
		{"down", -1, true},
		{"0", 0, true},
		{"clear", 0, true},
		{"", 0, false},
		{"2", 0, false},
		{"like", 0, false},
	}
	for _, tc := range cases {
		got, ok := parseCommentVote(tc.in)
		if ok != tc.wantOK || got != tc.want {
			t.Errorf("parseCommentVote(%q) = (%d, %v), want (%d, %v)",
				tc.in, got, ok, tc.want, tc.wantOK)
		}
	}
}
