package rpc

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/pagination"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

var queuePermissions = []struct {
	queue      orderv1.UndoQueue
	permission string
}{
	{orderv1.UndoQueue_UNDO_QUEUE_WAITING_SELLER, staffperm.ReturnView},
	{orderv1.UndoQueue_UNDO_QUEUE_NOT_BOOKED, staffperm.RefundView},
	{orderv1.UndoQueue_UNDO_QUEUE_REFUSED, staffperm.RefundView},
	{orderv1.UndoQueue_UNDO_QUEUE_STUCK, staffperm.RefundView},
	{orderv1.UndoQueue_UNDO_QUEUE_ON_THE_WAY, staffperm.RefundView},
	{orderv1.UndoQueue_UNDO_QUEUE_SELLER_OWES, staffperm.ReturnView},
	{orderv1.UndoQueue_UNDO_QUEUE_OWES_RULED, staffperm.ReturnView},
	{orderv1.UndoQueue_UNDO_QUEUE_IN_DISPUTE, staffperm.DisputeView},
}

func (h *OrderHandler) ListUndoWork(ctx context.Context, req *orderv1.ListUndoWorkRequest) (*orderv1.ListUndoWorkResponse, error) {
	principal, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	queue := req.GetQueue()
	var open []orderv1.UndoQueue
	allowed := queue == orderv1.UndoQueue_UNDO_QUEUE_UNSPECIFIED
	for _, q := range queuePermissions {
		if principal.Type == auth.TypeUser && principal.HasScope(q.permission) {
			open = append(open, q.queue)
			allowed = allowed || q.queue == queue
		}
	}
	if len(open) == 0 {
		return nil, status.Error(codes.PermissionDenied, "return.view, refund.view or dispute.view is required")
	}
	if _, known := orderv1.UndoQueue_name[int32(queue)]; !known {
		return nil, status.Error(codes.InvalidArgument, "unknown queue")
	}
	if !allowed {
		return nil, status.Error(codes.PermissionDenied, "no right to this queue")
	}
	after, err := staffCursor(req.GetPage().GetCursor())
	if err != nil {
		return nil, err
	}
	res := &orderv1.ListUndoWorkResponse{}
	if queue != orderv1.UndoQueue_UNDO_QUEUE_UNSPECIFIED {
		items, next, err := h.svc.ListUndoWork(ctx, queue, after, pagination.Clamp(int(req.GetPage().GetPageSize()), 20, 100))
		if err != nil {
			return nil, h.fail(ctx, err)
		}
		res.Page = staffPage(next)
		for _, item := range items {
			res.Items = append(res.Items, &orderv1.UndoWork{
				Undo: h.undoFor(readerOf(principal, item.Order), item.Order, item.Row), Since: timestamppb.New(item.Work.Since), Late: item.Work.Late,
			})
		}
	}
	counts, err := h.svc.CountUndoWork(ctx, open)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	for _, c := range counts {
		count := &orderv1.UndoQueueCount{Queue: c.Queue, Count: c.Count}
		if c.Oldest != nil {
			count.OldestSince = timestamppb.New(*c.Oldest)
		}
		res.Counts = append(res.Counts, count)
	}
	return res, nil
}
