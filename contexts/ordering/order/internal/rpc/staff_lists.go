package rpc

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/pagination"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func (h *OrderHandler) ListOrdersForStaff(ctx context.Context, req *orderv1.ListOrdersForStaffRequest) (*orderv1.ListOrdersForStaffResponse, error) {
	if _, err := requireStaff(ctx, staffperm.OrderView); err != nil {
		return nil, err
	}
	statuses, err := staffStatuses[store.OrderStatus](req.GetStatuses(), orderv1.OrderStatus_name)
	if err != nil {
		return nil, err
	}
	f := store.StaffOrdersFilter{
		OrderID: req.GetOrderId(), BuyerID: req.GetBuyerId(), SellerID: req.GetSellerId(), Statuses: statuses,
		Size: pagination.Clamp(int(req.GetPage().GetPageSize()), 20, 100),
	}
	if t := req.GetCreatedFrom(); t != nil {
		from := t.AsTime()
		f.From = &from
	}
	if t := req.GetCreatedTo(); t != nil {
		to := t.AsTime()
		f.To = &to
	}
	if f.From != nil && f.To != nil && f.To.Before(*f.From) {
		return nil, status.Error(codes.InvalidArgument, "created_to must not be before created_from")
	}
	if f.Cursor, err = staffCursor(req.GetPage().GetCursor()); err != nil {
		return nil, err
	}
	rows, next, err := h.svc.ListStaffOrders(ctx, f)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	out := &orderv1.ListOrdersForStaffResponse{Page: staffPage(next)}
	for _, r := range rows {
		out.Orders = append(out.Orders, toStaffOrderRow(r))
	}
	return out, nil
}

func (h *OrderHandler) ListReturnsForStaff(ctx context.Context, req *orderv1.ListReturnsForStaffRequest) (*orderv1.ListReturnsForStaffResponse, error) {
	principal, err := requireStaff(ctx, staffperm.ReturnView)
	if err != nil {
		return nil, err
	}
	statuses, err := staffStatuses[store.ReturnStatus](req.GetStatuses(), orderv1.ReturnStatus_name)
	if err != nil {
		return nil, err
	}
	f := store.StaffReturnsFilter{
		OrderID: req.GetOrderId(), BuyerID: req.GetBuyerId(), SellerID: req.GetSellerId(), Statuses: statuses,
		Size: pagination.Clamp(int(req.GetPage().GetPageSize()), 20, 100),
	}
	if f.Cursor, err = staffCursor(req.GetPage().GetCursor()); err != nil {
		return nil, err
	}
	rows, next, err := h.svc.ListStaffReturns(ctx, f)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	out := &orderv1.ListReturnsForStaffResponse{Page: staffPage(next)}
	for _, r := range rows {
		w := toWireOrderReturn(r.Return)
		w.CanEscalate = r.CanEscalate
		setReturnParts(w, r.Parts)
		row := &orderv1.StaffReturnRow{ReturnRequest: w, PaidOnline: r.PaidOnline}
		if v := r.Undo; v != nil {
			row.Undo = h.undoFor(readerOf(principal, v.Order), v.Order, v.Row)
		}
		out.Returns = append(out.Returns, row)
	}
	return out, nil
}

func staffStatuses[S ~int32, P ~int32](in []P, names map[int32]string) ([]S, error) {
	var out []S
	for _, st := range in {
		if _, known := names[int32(st)]; !known || st == 0 {
			return nil, status.Error(codes.InvalidArgument, "unknown status")
		}
		out = append(out, S(st))
	}
	return out, nil
}

func staffCursor(s string) (*store.StaffCursor, error) {
	if s == "" {
		return nil, nil
	}
	c, err := decodeSellerCursor(s)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid cursor")
	}
	return c, nil
}

func staffPage(next *store.StaffCursor) *commonv1.PageResponse {
	p := &commonv1.PageResponse{Total: -1}
	if next != nil {
		p.NextCursor = encodeSellerCursor(*next)
	}
	return p
}

func toStaffOrderRow(r store.StaffOrderRow) *orderv1.StaffOrderRow {
	w := &orderv1.StaffOrderRow{
		Id: r.ID, BuyerId: r.BuyerID, SellerId: r.SellerID, Status: orderv1.OrderStatus(r.Status),
		TotalAmount: r.TotalAmount, Currency: r.Currency, PaymentMethod: paymentv1.PaymentMethod(r.PaymentMethod),
		ItemCount: r.ItemCount, CreatedAt: timestamppb.New(r.CreatedAt),
	}
	if r.PaidAt != nil {
		w.PaidAt = timestamppb.New(*r.PaidAt)
	}
	return w
}
