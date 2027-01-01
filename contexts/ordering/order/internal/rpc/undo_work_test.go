package rpc_test

import (
	"context"
	"slices"
	"testing"

	"google.golang.org/grpc/codes"

	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func TestARightOpensOnlyItsQueues(t *testing.T) {
	e := newUndoViewRig(t)
	returnQueues := []orderv1.UndoQueue{1, 6, 7}
	refundQueues := []orderv1.UndoQueue{2, 3, 4, 5}
	for name, c := range map[string]struct {
		ctx  context.Context
		open []orderv1.UndoQueue
	}{
		"return viewer":  {scopedUser("adm-1", staffperm.ReturnView), returnQueues},
		"refund viewer":  {scopedUser("adm-2", staffperm.RefundView), refundQueues},
		"order viewer":   {scopedUser("adm-3", staffperm.OrderView), nil},
		"dispute viewer": {scopedUser("adm-4", staffperm.DisputeView), []orderv1.UndoQueue{orderv1.UndoQueue_UNDO_QUEUE_IN_DISPUTE}},
		"seller":         {rmaSeller(), nil},
		"service":        {serviceCtx(append(staffperm.All(), "order.read")...), nil},
	} {
		for _, queue := range []orderv1.UndoQueue{0, 1, 2, 3, 4, 5, 6, 7, orderv1.UndoQueue_UNDO_QUEUE_IN_DISPUTE} {
			res, err := e.h.ListUndoWork(c.ctx, &orderv1.ListUndoWorkRequest{Queue: queue})
			if c.open == nil || queue != 0 && !slices.Contains(c.open, queue) {
				if codeOf(err) != codes.PermissionDenied {
					t.Errorf("%s, %s = %v", name, queue, err)
				}
				continue
			}
			if err != nil {
				t.Errorf("%s, %s = %v", name, queue, err)
				continue
			}
			var counted []orderv1.UndoQueue
			for _, count := range res.GetCounts() {
				counted = append(counted, count.GetQueue())
			}
			slices.Sort(counted)
			if !slices.Equal(counted, c.open) {
				t.Errorf("%s counts %v", name, counted)
			}
		}
	}
	_, err := e.h.ListUndoWork(context.Background(), &orderv1.ListUndoWorkRequest{})
	wantCode(t, err, codes.Unauthenticated)
	_, err = e.h.ListUndoWork(workStaff(), &orderv1.ListUndoWorkRequest{Queue: 99})
	wantCode(t, err, codes.InvalidArgument)
	_, err = e.h.ListUndoWork(workStaff(), &orderv1.ListUndoWorkRequest{Queue: 1, Page: &commonv1.PageRequest{Cursor: "?"}})
	wantCode(t, err, codes.InvalidArgument)
}
