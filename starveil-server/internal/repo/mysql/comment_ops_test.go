package mysql

import "testing"

func TestComputeCommentVoteDelta(t *testing.T) {
	cases := []struct {
		name                       string
		oldVote                    int
		hasVote                    bool
		requested                  int
		wantNext, wantUp, wantDown int
	}{
		{"fresh_up", 0, false, 1, 1, 1, 0},
		{"fresh_down", 0, false, -1, -1, 0, 1},
		{"fresh_clear_noop", 0, false, 0, 0, 0, 0},
		{"toggle_up_off", 1, true, 1, 0, -1, 0},
		{"toggle_down_off", -1, true, -1, 0, 0, -1},
		{"switch_up_to_down", 1, true, -1, -1, -1, 1},
		{"switch_down_to_up", -1, true, 1, 1, 1, -1},
		{"explicit_clear_from_up", 1, true, 0, 0, -1, 0},
		{"explicit_clear_from_down", -1, true, 0, 0, 0, -1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			next, up, down := computeCommentVoteDelta(tc.oldVote, tc.hasVote, tc.requested)
			if next != tc.wantNext || up != tc.wantUp || down != tc.wantDown {
				t.Fatalf("got (%d, %d, %d), want (%d, %d, %d)",
					next, up, down, tc.wantNext, tc.wantUp, tc.wantDown)
			}
		})
	}
}

func TestClampNonNegative(t *testing.T) {
	if clampNonNegative(-3) != 0 {
		t.Fatal("negative must clamp to 0")
	}
	if clampNonNegative(0) != 0 || clampNonNegative(5) != 5 {
		t.Fatal("non-negative must stay unchanged")
	}
}
