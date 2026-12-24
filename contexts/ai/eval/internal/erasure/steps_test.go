package erasure

import (
	"slices"
	"testing"
)

func TestTheRolesOfAnErasedUserDecideTheSteps(t *testing.T) {
	buyer := []string{
		"lock_buyer", "write_tombstone", "collect_traces", "delete_feedback",
		"delete_behaviour", "delete_pending_votes", "queue_score_purge", "delete_trace_data",
	}
	labeler := []string{"new_pseudonym", "anonymise_labels", "anonymise_tasks", "anonymise_weights"}
	both := slices.Concat(buyer, labeler)
	for name, tc := range map[string]struct {
		roles []string
		want  []string
	}{
		"admin":            {[]string{"admin"}, labeler},
		"moderator":        {[]string{"moderator"}, labeler},
		"labeler":          {[]string{"labeler"}, labeler},
		"seller and buyer": {[]string{"seller", "buyer"}, both},
		"buyer":            {[]string{"buyer"}, buyer},
		"buyer twice":      {[]string{"buyer", "buyer"}, buyer},
		"nil roles":        {nil, both},
		"empty roles":      {[]string{}, both},
	} {
		t.Run(name, func(t *testing.T) {
			for range 2 {
				var got []string
				for _, s := range stepsFor(tc.roles) {
					got = append(got, s.name)
				}
				if !slices.Equal(got, tc.want) {
					t.Errorf("steps = %v, want %v", got, tc.want)
				}
			}
		})
	}
}
