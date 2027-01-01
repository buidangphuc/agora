package rpc

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func (h *Handler) GetOrderStatement(ctx context.Context, req *paymentv1.GetOrderStatementRequest) (*paymentv1.GetOrderStatementResponse, error) {
	p, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if req.GetOrderId() == "" {
		return nil, status.Error(codes.InvalidArgument, "order_id is required")
	}
	reader := store.StatementReader{Staff: isStaff(p, staffperm.PaymentView)}
	if p.Type == auth.TypeUser {
		reader.UserID = p.ID
	}
	notFound := status.Error(codes.NotFound, "statement not found")
	if reader.UserID == "" && !reader.Staff {
		return nil, notFound
	}
	st, err := h.svc.GetOrderStatement(ctx, req.GetOrderId(), reader)
	if errors.Is(err, store.ErrNoStatement) {
		return nil, notFound
	}
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	res, err := toWireStatement(st)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return res, nil
}

func toWireStatement(st store.OrderStatement) (*paymentv1.GetOrderStatementResponse, error) {
	res := &paymentv1.GetOrderStatementResponse{
		OrderId:           st.OrderID,
		SellerId:          st.SellerID,
		Net:               st.Net,
		CommissionRateBps: st.CommissionRateBps,
		XuCredited:        st.XuCredited,
		OtherSellerIds:    st.OtherSellerIDs,
	}
	for _, e := range st.Entries {
		entry, err := toWireLedgerEntry(e)
		if err != nil {
			return nil, err
		}
		res.Entries = append(res.Entries, entry)
	}
	for _, t := range st.Totals {
		res.Totals = append(res.Totals, &paymentv1.StatementTotal{Type: t.Type, Amount: t.Amount})
	}
	if st.ReleasedAt != nil {
		res.ReleasedAt = timestamppb.New(*st.ReleasedAt)
	}
	if st.Cash != nil {
		res.Cash = &paymentv1.StatementCash{Received: st.Cash.Received, GivenBack: st.Cash.GivenBack}
	}
	return res, nil
}
