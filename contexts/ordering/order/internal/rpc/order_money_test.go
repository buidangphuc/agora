package rpc_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/rpc"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

type moneyBooks struct {
	pages [][]store.OrderMoney
	after []store.OrderMoneyCursor
}

func (b *moneyBooks) ListOrderMoney(_ context.Context, _, _ time.Time, after store.OrderMoneyCursor, _ int) ([]store.OrderMoney, error) {
	b.after = append(b.after, after)
	return b.pages[len(b.after)-1], nil
}

func (b *moneyBooks) OrderMoneyByIDs(_ context.Context, ids []string) ([]store.OrderMoney, error) {
	return []store.OrderMoney{{OrderID: ids[0]}}, nil
}

func moneyHandler(t *testing.T, b rpc.MoneyBooks) *rpc.OrderHandler {
	t.Helper()
	return newHandler(t, newSvc(t, nil, nil, nil, nil, nil, nil, nil), nil, nil).WithMoneyBooks(b)
}

func period(from, to time.Time) *orderv1.ListOrderMoneyRequest {
	return &orderv1.ListOrderMoneyRequest{UpdatedFrom: timestamppb.New(from), UpdatedTo: timestamppb.New(to)}
}

func TestOnlyAServiceWithTheScopeReadsOrderMoney(t *testing.T) {
	h := moneyHandler(t, &moneyBooks{})
	req := &orderv1.ListOrderMoneyRequest{OrderIds: []string{"o1"}}
	for name, tc := range map[string]struct {
		ctx  context.Context
		want codes.Code
	}{
		"visitor":                   {t.Context(), codes.Unauthenticated},
		"buyer":                     {incomingPrincipalCtx("buyer_1", "buyer"), codes.PermissionDenied},
		"admin":                     {adminCtx(), codes.PermissionDenied},
		"service without the scope": {serviceCtx("order.read"), codes.PermissionDenied},
		"service":                   {serviceCtx("order.internal.read"), codes.OK},
	} {
		if _, err := h.ListOrderMoney(tc.ctx, req); status.Code(err) != tc.want {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
	}
}

func TestABadPeriodIsRefused(t *testing.T) {
	svc := serviceCtx("order.internal.read")
	now := time.Now()
	both := period(now.Add(-time.Hour), now)
	both.OrderIds = []string{"o1"}
	cursor := period(now.Add(-time.Hour), now)
	cursor.Cursor = "made up"
	for name, req := range map[string]*orderv1.ListOrderMoneyRequest{
		"nothing":  {},
		"half":     {UpdatedFrom: timestamppb.New(now)},
		"both":     both,
		"reversed": period(now, now.Add(-time.Hour)),
		"empty":    period(now, now),
		"201 ids":  {OrderIds: make([]string, 201)},
		"cursor":   cursor,
	} {
		if _, err := moneyHandler(t, &moneyBooks{}).ListOrderMoney(svc, req); status.Code(err) != codes.InvalidArgument {
			t.Errorf("%s: %v, want InvalidArgument", name, err)
		}
	}

	at := now.Add(-time.Minute).Truncate(time.Microsecond)
	full := make([]store.OrderMoney, 500)
	full[499] = store.OrderMoney{OrderID: "last", UpdatedAt: at}
	books := &moneyBooks{pages: [][]store.OrderMoney{full, {{OrderID: "tail"}}}}
	h := moneyHandler(t, books)
	req := period(now.Add(-time.Hour), now)
	first, err := h.ListOrderMoney(svc, req)
	if err != nil || first.GetNextCursor() == "" {
		t.Fatalf("first page: %v, %v", first.GetNextCursor(), err)
	}
	req.Cursor = first.GetNextCursor()
	second, err := h.ListOrderMoney(svc, req)
	if err != nil || second.GetNextCursor() != "" || len(second.GetOrders()) != 1 {
		t.Fatalf("second page: %v, %v", second, err)
	}
	if got := books.after[1]; got.ID != "last" || !got.UpdatedAt.Equal(at) {
		t.Errorf("the second page starts after %+v, want the last order of the first", got)
	}
}

func TestARefundedReturnNamesItsUndoOnTheWire(t *testing.T) {
	books := &moneyBooks{pages: [][]store.OrderMoney{{{OrderID: "o1", RefundedReturns: []store.RefundedReturn{
		{ID: "r1", UndoID: "return:r1", Amount: 5}, {ID: "r2", UndoID: "return:r2", Amount: 7},
	}}}}}
	now := time.Now()
	resp, err := moneyHandler(t, books).ListOrderMoney(serviceCtx("order.internal.read"), period(now.Add(-time.Hour), now))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, ret := range resp.GetOrders()[0].GetRefundedReturns() {
		got = append(got, ret.GetReturnId()+" "+ret.GetUndoId())
	}
	if want := []string{"r1 return:r1", "r2 return:r2"}; !slices.Equal(got, want) {
		t.Errorf("returns = %v, want %v", got, want)
	}
}

func TestOrderMoneyCarriesTheUndos(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	books := &moneyBooks{pages: [][]store.OrderMoney{{{OrderID: "o1", ReturnsClosedAt: &at, Undos: []store.UndoMoney{{
		ID: "rpc:1", Seq: 2, Kind: orderv1.UndoKind_UNDO_KIND_GOODWILL, Channel: orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER,
		BorneBy: orderv1.UndoBearer_UNDO_BEARER_AGORA, Before: 1, Goods: 2, Shipping: 3, Money: 4, Xu: 5, Voucher: 6, VoucherGoods: 7,
		AllGoodsUndone: true, BookingState: paymentv1.UndoBookingState_UNDO_BOOKING_STATE_REFUSED, AnswerVersion: 8,
		MoneyState: orderv1.UndoMoneyState_UNDO_MONEY_STATE_TO_SEND, DecidedAt: at,
	}}}}}}
	res, err := moneyHandler(t, books).ListOrderMoney(serviceCtx("order.internal.read"), period(at, at.Add(time.Hour)))
	if err != nil {
		t.Fatal(err)
	}
	want := &orderv1.OrderMoney{
		OrderId: "o1", ReturnsClosedAt: timestamppb.New(at),
		Undos: []*orderv1.UndoMoney{{
			UndoId: "rpc:1", Seq: 2, Kind: orderv1.UndoKind_UNDO_KIND_GOODWILL, Channel: orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER,
			BorneBy: orderv1.UndoBearer_UNDO_BEARER_AGORA, BeforeValue: 1, GoodsValue: 2, ShippingValue: 3, Money: 4, Xu: 5,
			PlatformVoucher: 6, PlatformVoucherGoods: 7, AllGoodsUndone: true,
			BookingState: paymentv1.UndoBookingState_UNDO_BOOKING_STATE_REFUSED, AnswerVersion: 8,
			MoneyState: orderv1.UndoMoneyState_UNDO_MONEY_STATE_TO_SEND, DecidedAt: timestamppb.New(at),
		}},
	}
	if !proto.Equal(res.GetOrders()[0], want) {
		t.Fatalf("order = %v, want %v", res.GetOrders()[0], want)
	}
}
