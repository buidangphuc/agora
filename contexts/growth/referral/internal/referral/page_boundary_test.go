package referral_test

import (
	"context"
	"testing"
	"time"

	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
)

func TestRewardPageHasACursorOnlyWhenMoreRewardsFollow(t *testing.T) {
	sized := func(cursor string) *commonv1.PageRequest { return &commonv1.PageRequest{PageSize: 2, Cursor: cursor} }
	for name, tc := range map[string]struct {
		rewards  int
		page     *commonv1.PageRequest
		wantRows int
		wantNext string
	}{
		"first of two full pages": {4, sized(""), 2, "2"},
		"last page is full":       {4, sized("2"), 2, ""},
		"only page is full":       {2, sized(""), 2, ""},
		"default size, full":      {20, nil, 20, ""},
		"default size, one more":  {21, nil, 20, "20"},
		"past the end":            {4, sized("50"), 0, ""},
		"cursor too large":        {4, sized("99999999999999999999"), 2, "2"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture()
			f.inviterWithRewards(t, "alice", tc.rewards, t0.Add(48*time.Hour))
			rows, next, err := f.svc.ListRewards(context.Background(), "alice", &referralv1.ListReferralRewardsRequest{Page: tc.page})
			if err != nil {
				t.Fatal(err)
			}
			if len(rows) != tc.wantRows || next != tc.wantNext {
				t.Errorf("%d rows, next cursor %q; want %d, %q", len(rows), next, tc.wantRows, tc.wantNext)
			}
		})
	}
}
