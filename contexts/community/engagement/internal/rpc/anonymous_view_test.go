package rpc_test

import (
	"context"
	"testing"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store/storetest"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
)

func TestAnAnonymousViewIsCountedButNotRemembered(t *testing.T) {
	for name, caller := range map[string]struct {
		ctx context.Context
		id  string
	}{
		"no principal":            {context.Background(), ""},
		"the anonymous principal": {principalCtx("anonymous", auth.TypeAnonymous), "anonymous"},
	} {
		t.Run(name, func(t *testing.T) {
			repo := storetest.NewFakeRepository()
			h := newHandler(t, deps{repo: repo})
			res := ok[*engagementv1.RecordViewResponse](t)(h.RecordView(caller.ctx, &engagementv1.RecordViewRequest{ListingId: "L1"}))
			if res.GetViewCount() != 1 {
				t.Errorf("view count = %d, want 1", res.GetViewCount())
			}
			ids, _, total, err := repo.GetRecentlyViewed(context.Background(), caller.id, "", 10)
			if err != nil || len(ids) != 0 || total != 0 {
				t.Errorf("history of the anonymous caller = %v (total %d) err %v, want none", ids, total, err)
			}
		})
	}
}
