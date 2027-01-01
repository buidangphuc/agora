package rpc_test

import (
	"context"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

var staffActor = store.By{Role: orderv1.UndoActor_UNDO_ACTOR_STAFF, ID: "adm-9"}

func (r *undoViewRig) list(ctx context.Context, t *testing.T, orderID string) *orderv1.ListOrderUndosResponse {
	t.Helper()
	res, err := r.h.ListOrderUndos(ctx, &orderv1.ListOrderUndosRequest{OrderId: orderID})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func (r *undoViewRig) goodwill(t *testing.T, orderID, id string, goods int64) {
	t.Helper()
	if _, err := r.returns.RefundGoodwill(t.Context(), orderID, staffActor,
		store.Goodwill{RefundID: id, Goods: goods, Note: "staff note"}, now()); err != nil {
		t.Fatal(err)
	}
}

func (r *undoViewRig) decided(t *testing.T, orderID string, amount int64) string {
	t.Helper()
	id := r.claim(t, orderID, amount)
	r.decide(rmaSeller(), t, id, approve)
	r.decide(rmaSeller(), t, id, refundNow)
	return id
}

func rowsOfKind(res *orderv1.ListOrderUndosResponse, kind orderv1.UndoKind) []*orderv1.OrderUndo {
	var out []*orderv1.OrderUndo
	for _, u := range res.GetUndos() {
		if u.GetKind() == kind {
			out = append(out, u)
		}
	}
	return out
}

func TestOnlineAndCashOrdersReadTheSame(t *testing.T) {
	e := newUndoViewRig(t)
	var lists [2][]*orderv1.OrderUndo
	for i, paid := range []bool{true, false} {
		o := e.delivered(t, paid)
		e.goodwill(t, o.ID, "g-"+o.ID, 20000)
		e.claim(t, o.ID, 82396)
		e.decide(rmaSeller(), t, e.claim(t, o.ID, 5000), reject)
		res := e.list(buyerCtxForRMA(), t, o.ID)
		lists[i] = res.GetUndos()
		if !slices.Contains(res.GetOrderActions(), orderv1.UndoAction_UNDO_ACTION_REQUEST_RETURN) {
			t.Fatalf("order actions = %v", res.GetOrderActions())
		}
	}
	if len(lists[0]) != 3 || len(lists[1]) != 3 {
		t.Fatalf("rows = %d and %d", len(lists[0]), len(lists[1]))
	}
	for i := range lists[0] {
		a, b := lists[0][i], lists[1][i]
		if a.GetKind() != b.GetKind() || a.GetMoney() != b.GetMoney() || a.GetXu() != b.GetXu() || a.GetAskedValue() != b.GetAskedValue() ||
			a.GetEstimated() != b.GetEstimated() {
			t.Errorf("row %d: online %v, cash %v", i, a, b)
		}
		if a.GetChannel() != orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER || b.GetChannel() != orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH {
			t.Errorf("row %d: channels %v and %v", i, a.GetChannel(), b.GetChannel())
		}
		if a.GetKind() != orderv1.UndoKind_UNDO_KIND_GOODWILL && a.GetStage() != b.GetStage() {
			t.Errorf("row %d: online %v, cash %v", i, a, b)
		}
	}
	rejected, open, gift := lists[0][0], lists[0][1], lists[0][2]
	if rejected.GetStage() != orderv1.UndoStage_UNDO_STAGE_RETURN_REJECTED || rejected.GetMoney() != 0 || rejected.GetAskedValue() != 5000 ||
		rejected.GetRejectReason() != orderv1.ReturnRejectReason_RETURN_REJECT_REASON_GOODS_USED || rejected.GetDeadlineAt() == nil {
		t.Errorf("rejected = %v", rejected)
	}
	if !open.GetEstimated() || open.GetMoney()+open.GetXu() != 82396 || open.GetUndoId() != "" || open.GetDeadlineAt() == nil ||
		open.GetStage() != orderv1.UndoStage_UNDO_STAGE_RETURN_WAITING_SELLER {
		t.Errorf("open = %v", open)
	}
	if gift.GetEstimated() || gift.GetUndoId() == "" || gift.GetStage() != orderv1.UndoStage_UNDO_STAGE_REFUND_BOOKING ||
		lists[1][2].GetStage() != orderv1.UndoStage_UNDO_STAGE_SELLER_OWES_CASH {
		t.Errorf("goodwill = %v and %v", gift, lists[1][2])
	}
}

func TestEachReaderGetsTheOwnFields(t *testing.T) {
	e := newUndoViewRig(t)
	o := e.delivered(t, true)
	e.goodwill(t, o.ID, "g1", 20000)
	e.decided(t, o.ID, 82396)
	e.claim(t, o.ID, 5000)
	e.exec(t, `UPDATE order_undos SET seller_net = -88135 WHERE order_id = $1`, o.ID)

	type fields struct{ note, seller, staff bool }
	for name, c := range map[string]struct {
		ctx  context.Context
		want fields
	}{
		"buyer":         {buyerCtxForRMA(), fields{note: true}},
		"seller":        {rmaSeller(), fields{note: true, seller: true}},
		"return viewer": {scopedUser("adm-1", staffperm.ReturnView), fields{note: true, seller: true, staff: true}},
		"refund viewer": {scopedUser("adm-2", staffperm.RefundView), fields{seller: true, staff: true}},
		"staff seller":  {scopedUser("seller_1", staffperm.RefundView), fields{note: true, seller: true, staff: true}},
	} {
		res := e.list(c.ctx, t, o.ID)
		var got fields
		for _, u := range res.GetUndos() {
			got.note = got.note || u.GetReturnNote() != ""
			got.seller = got.seller || u.GetSellerNet() != 0 && u.GetBorneBy() != 0 && u.GetPlatformVoucher() != 0 ||
				got.seller
			got.staff = got.staff || u.GetActor() != 0 && u.GetBookingState() != 0
			if !c.want.seller && (u.GetBorneBy() != 0 || u.GetSellerNet() != 0 || u.GetPlatformVoucher() != 0) {
				t.Errorf("%s reads a field of the seller: %v", name, u)
			}
			if !c.want.staff && (u.GetActor() != 0 || u.GetBookingState() != 0 || u.GetRefusal() != 0 || u.GetStaffNote() != "") {
				t.Errorf("%s reads a field of staff: %v", name, u)
			}
		}
		if got != c.want {
			t.Errorf("%s = %+v, want %+v", name, got, c.want)
		}
		if name != "buyer" && len(res.GetOrderActions()) != 0 {
			t.Errorf("%s gets order actions %v", name, res.GetOrderActions())
		}
	}
	gift := rowsOfKind(e.list(scopedUser("adm-2", staffperm.RefundView), t, o.ID), orderv1.UndoKind_UNDO_KIND_GOODWILL)
	if len(gift) != 1 || gift[0].GetStaffNote() != "staff note" {
		t.Errorf("goodwill of staff = %v", gift)
	}
}

func TestNobodyElseReadsTheUndos(t *testing.T) {
	e := newUndoViewRig(t)
	o := e.delivered(t, true)
	req := &orderv1.ListOrderUndosRequest{OrderId: o.ID}
	_, err := e.h.ListOrderUndos(context.Background(), req)
	wantCode(t, err, codes.Unauthenticated)
	for name, ctx := range map[string]context.Context{
		"another buyer":  incomingPrincipalCtx("buyer_2", "buyer"),
		"another seller": sellerCtx("seller_2"),
		"order viewer":   scopedUser("adm-1", staffperm.OrderView),
		"a service":      serviceCtx(append(staffperm.All(), "order.read")...),
	} {
		if _, err := e.h.ListOrderUndos(ctx, req); codeOf(err) != codes.PermissionDenied {
			t.Errorf("%s = %v", name, err)
		}
	}
	_, err = e.h.ListOrderUndos(buyerCtxForRMA(), &orderv1.ListOrderUndosRequest{OrderId: "no-such-order"})
	wantCode(t, err, codes.NotFound)
	_, err = e.h.ListOrderUndos(buyerCtxForRMA(), &orderv1.ListOrderUndosRequest{})
	wantCode(t, err, codes.InvalidArgument)
}

func TestAnUnpaidCancelNamesNoMoney(t *testing.T) {
	e := newUndoViewRig(t)
	cancel := func() store.Order {
		o := e.placed(t, false)
		if _, err := e.h.CancelOrder(buyerCtxForRMA(), &orderv1.CancelOrderRequest{
			Id: o.ID, ReasonCode: orderv1.CancelReason_CANCEL_REASON_CHANGED_MIND,
		}); err != nil {
			t.Fatal(err)
		}
		return o
	}
	rows := e.list(buyerCtxForRMA(), t, cancel().ID).GetUndos()
	if len(rows) != 1 || rows[0].GetMoney() != 0 || rows[0].GetXu() != 37000 || rows[0].GetReturnId() != "" ||
		rows[0].GetCancelReason() != orderv1.CancelReason_CANCEL_REASON_CHANGED_MIND ||
		rows[0].GetStage() != orderv1.UndoStage_UNDO_STAGE_CANCELLED_NOT_COLLECTED {
		t.Fatalf("rows = %v", rows)
	}
	late := cancel()
	if _, err := e.orders.ApplyUndoAnswer(t.Context(), store.UndoAnswer{
		UndoID: "cancel:" + late.ID, OrderID: late.ID, Version: 1, Booking: paymentv1.UndoBookingState_UNDO_BOOKING_STATE_BOOKED,
		Transfer: paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_ON_THE_WAY, LateMoney: 392000,
	}, now()); err != nil {
		t.Fatal(err)
	}
	rows = e.list(buyerCtxForRMA(), t, late.ID).GetUndos()
	if len(rows) != 1 || rows[0].GetMoney() != 392000 || rows[0].GetChannel() != orderv1.UndoChannel_UNDO_CHANNEL_NONE {
		t.Fatalf("rows = %v", rows)
	}
}

type failingQuery struct{ match atomic.Pointer[string] }

func (f *failingQuery) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if m := f.match.Load(); m != nil && strings.Contains(data.SQL, *m) {
		cancelled, cancel := context.WithCancel(ctx)
		cancel()
		return cancelled
	}
	return ctx
}

func (f *failingQuery) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestAFailedReadIsNotAnEmptyList(t *testing.T) {
	cfg, err := pgxpool.ParseConfig(testkit.MigratedDB(t).App)
	if err != nil {
		t.Fatal(err)
	}
	fail := &failingQuery{}
	cfg.ConnConfig.Tracer = fail
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	orders := store.NewPostgresOrderRepository(pool, nil)
	h := newHandler(t, newSvc(t, orders, nil, nil, nil, nil, nil), nil, nil)
	o, err := orders.CreateOrder(t.Context(), store.Order{Items: oneLine(1000), BuyerID: "buyer_1", SellerID: "seller_1", TotalAmount: 1000, Currency: "VND"})
	if err != nil {
		t.Fatal(err)
	}
	req := &orderv1.ListOrderUndosRequest{OrderId: o.ID}
	if _, err := h.ListOrderUndos(buyerCtxForRMA(), req); err != nil {
		t.Fatal(err)
	}
	for _, match := range []string{"FROM orders WHERE", "FROM order_returns", "FROM order_undos WHERE order_id"} {
		fail.match.Store(&match)
		res, err := h.ListOrderUndos(buyerCtxForRMA(), req)
		if err == nil || res != nil {
			t.Errorf("%s: %v, %v", match, res, err)
		}
	}
}

func TestAClaimThatCannotBeCalculatedHidesNothing(t *testing.T) {
	e := newUndoViewRig(t)
	o := e.delivered(t, false)
	e.decided(t, o.ID, 82396)
	open := e.claim(t, o.ID, 5000)
	e.exec(t, `UPDATE orders SET platform_discount_amount = -1 WHERE id = $1`, o.ID)
	for name, ctx := range map[string]context.Context{
		"buyer": buyerCtxForRMA(), "seller": rmaSeller(), "staff": scopedUser("adm-1", staffperm.ReturnView, staffperm.ReturnDecide),
	} {
		res := e.list(ctx, t, o.ID)
		if len(res.GetUndos()) != 2 {
			t.Fatalf("%s: %v", name, res.GetUndos())
		}
		claim, owed := res.GetUndos()[0], res.GetUndos()[1]
		if claim.GetReturnId() != open || !claim.GetPartsUnknown() || claim.GetMoney() != 0 || claim.GetXu() != 0 || owed.GetPartsUnknown() {
			t.Errorf("%s: %v", name, res.GetUndos())
		}
		want := []orderv1.UndoAction{orderv1.UndoAction_UNDO_ACTION_REJECT}
		if name == "buyer" {
			want = nil
		}
		if !slices.Equal(claim.GetAllowedActions(), want) || len(owed.GetAllowedActions()) == 0 {
			t.Errorf("%s actions: %v and %v", name, claim.GetAllowedActions(), owed.GetAllowedActions())
		}
		if slices.Contains(res.GetOrderActions(), orderv1.UndoAction_UNDO_ACTION_REQUEST_RETURN) {
			t.Errorf("%s: %v", name, res.GetOrderActions())
		}
	}
}

func TestStaffReadWhyACashClaimWasClosed(t *testing.T) {
	e := newUndoViewRig(t)
	o := e.delivered(t, false)
	e.goodwill(t, o.ID, "g1", 20000)
	staff := scopedUser("adm-2", staffperm.RefundView)
	gift := rowsOfKind(e.list(staff, t, o.ID), orderv1.UndoKind_UNDO_KIND_GOODWILL)
	if len(gift) != 1 {
		t.Fatalf("goodwill = %v", gift)
	}
	if _, err := e.h.CloseCashClaim(scopedUser("ops", staffperm.ReturnDecide),
		&orderv1.CloseCashClaimRequest{ReturnId: gift[0].GetReturnId(), Note: "the seller left"}); err != nil {
		t.Fatal(err)
	}
	gift = rowsOfKind(e.list(staff, t, o.ID), orderv1.UndoKind_UNDO_KIND_GOODWILL)
	if len(gift) != 1 || gift[0].GetStaffNote() != "the seller left" {
		t.Errorf("closed goodwill of staff = %v", gift)
	}
}

func (r *undoViewRig) claimed(t *testing.T, req *orderv1.CreateReturnRequestRequest) string {
	t.Helper()
	res, err := r.h.CreateReturnRequest(buyerCtxForRMA(), req)
	if err != nil {
		t.Fatal(err)
	}
	return res.GetReturnRequest().GetId()
}

func rowOfReturn(t *testing.T, undos []*orderv1.OrderUndo, returnID string) *orderv1.OrderUndo {
	t.Helper()
	for _, u := range undos {
		if u.GetReturnId() == returnID {
			return u
		}
	}
	t.Fatalf("no row of %s in %v", returnID, undos)
	return nil
}

func TestTheShippingFeeStandsBesideTheAmount(t *testing.T) {
	e := newUndoViewRig(t)
	all := func(code orderv1.ReturnReason) (store.Order, string) {
		o := e.twoLines(t)
		return o, e.claimed(t, claimFor(claimAll(o.ID, "broken", o.Items), code))
	}
	fee := func(orderID, returnID string) int64 {
		t.Helper()
		seller := rowOfReturn(t, e.list(rmaSeller(), t, orderID).GetUndos(), returnID)
		buyer := rowOfReturn(t, e.list(buyerCtxForRMA(), t, orderID).GetUndos(), returnID)
		if seller.GetShippingValue() != buyer.GetShippingValue() {
			t.Errorf("seller reads %d and buyer %d", seller.GetShippingValue(), buyer.GetShippingValue())
		}
		return seller.GetShippingValue()
	}
	o, id := all(orderv1.ReturnReason_RETURN_REASON_DEFECTIVE)
	if got := fee(o.ID, id); got != 30000 {
		t.Errorf("defective = %d", got)
	}
	o, id = all(orderv1.ReturnReason_RETURN_REASON_CHANGED_MIND)
	if got := fee(o.ID, id); got != 0 {
		t.Errorf("changed mind = %d", got)
	}
	o = e.twoLines(t)
	first := e.claimed(t, claimUnits(o.ID, "broken", []*orderv1.OrderItemUnits{units(o.Items[0], 2)}))
	e.decide(rmaSeller(), t, first, approve)
	e.decide(rmaSeller(), t, first, refundNow)
	last := e.claimed(t, claimUnits(o.ID, "broken", []*orderv1.OrderItemUnits{units(o.Items[1], 1)}))
	if got := fee(o.ID, first); got != 0 {
		t.Errorf("the decided return = %d", got)
	}
	if got := fee(o.ID, last); got != 30000 {
		t.Errorf("the last return = %d", got)
	}
	row := rowOfReturn(t, e.list(rmaSeller(), t, o.ID).GetUndos(), last)
	if row.GetMoney()+row.GetXu() != 130000 {
		t.Errorf("the last return holds the fee: %v", row)
	}
	o = e.twoLines(t)
	if got := fee(o.ID, e.claimed(t, claimAmount(o.ID, "lost", 300000))); got != 0 {
		t.Errorf("without goods = %d", got)
	}
}

func TestEachReaderGetsTheLines(t *testing.T) {
	e := newUndoViewRig(t)
	o := e.shipped(t, store.Order{
		TotalAmount: 430000, ShippingFee: 30000,
		Items: []store.OrderItem{
			{ListingID: "l1", Title: "Cup", VariantName: "Red", Quantity: 3, UnitPrice: 100000},
			{ListingID: "l2", Title: "Pot", Quantity: 1, UnitPrice: 100000},
		},
	})
	back := e.claimed(t, claimUnits(o.ID, "broken", []*orderv1.OrderItemUnits{units(o.Items[0], 1)}))
	e.decide(rmaSeller(), t, back, approve)
	e.decide(rmaSeller(), t, back, refundNow)
	e.exec(t, `UPDATE order_undos SET stock_state = 'returned', stock_state_at = now() WHERE return_id = $1`, back)
	e.exec(t, `UPDATE order_undo_lines SET restock_quantity = 1 WHERE undo_id = 'return:' || $1`, back)
	open := e.claimed(t, claimUnits(o.ID, "broken", []*orderv1.OrderItemUnits{units(o.Items[0], 1), units(o.Items[1], 1)}))
	money := e.claimed(t, claimAmount(o.ID, "lost", 1000))

	for name, c := range map[string]struct {
		ctx           context.Context
		titles, stock bool
	}{
		"buyer":         {buyerCtxForRMA(), true, false},
		"seller":        {rmaSeller(), true, true},
		"return viewer": {scopedUser("adm-1", staffperm.ReturnView), true, true},
		"refund viewer": {scopedUser("adm-2", staffperm.RefundView), false, true},
	} {
		rows := e.list(c.ctx, t, o.ID).GetUndos()
		decided, pending, without := rowOfReturn(t, rows, back), rowOfReturn(t, rows, open), rowOfReturn(t, rows, money)
		if without.GetReturnKind() != orderv1.ReturnKind_RETURN_KIND_REFUND_ONLY || len(without.GetLines()) != 0 || without.GetAskedValue() != 1000 ||
			without.GetStockState() != 0 {
			t.Errorf("%s without goods: %v", name, without)
		}
		title := ""
		if c.titles {
			title = "Cup"
		}
		if decided.GetReturnKind() != orderv1.ReturnKind_RETURN_KIND_GOODS || decided.GetAskedValue() != 100000 || len(decided.GetLines()) != 1 {
			t.Fatalf("%s decided: %v", name, decided)
		}
		line := decided.GetLines()[0]
		if line.GetOrderItemId() != o.Items[0].ID || line.GetQuantity() != 1 || line.GetGoodsValue() != 100000 || line.GetTitle() != title ||
			(line.GetVariantName() != "") != c.titles {
			t.Errorf("%s decided line: %v", name, line)
		}
		wantState := orderv1.UndoStockState_UNDO_STOCK_STATE_UNSPECIFIED
		if c.stock {
			wantState = orderv1.UndoStockState_UNDO_STOCK_STATE_RETURNED
		}
		if decided.GetStockState() != wantState || (line.RestockQuantity != nil) != c.stock || c.stock && line.GetRestockQuantity() != 1 {
			t.Errorf("%s stock: %v", name, decided)
		}
		if len(pending.GetLines()) != 2 || pending.GetLines()[1].GetOrderItemId() != o.Items[1].ID || pending.GetLines()[1].GetQuantity() != 1 ||
			pending.GetLines()[1].GetGoodsValue() != 0 || pending.GetStockState() != 0 {
			t.Errorf("%s pending: %v", name, pending)
		}
	}

	queue, err := e.h.ListUndoWork(scopedUser("adm-1", staffperm.ReturnView), &orderv1.ListUndoWorkRequest{Queue: orderv1.UndoQueue_UNDO_QUEUE_WAITING_SELLER})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range queue.GetItems() {
		if item.GetUndo().GetReturnId() == open {
			found = true
			if lines := item.GetUndo().GetLines(); len(lines) != 2 || lines[0].GetTitle() != "Cup" {
				t.Errorf("queue: %v", item.GetUndo())
			}
		}
	}
	if !found {
		t.Errorf("no row of %s in %v", open, queue)
	}
}

func TestADisputeIsShownToItsReaders(t *testing.T) {
	e := newUndoViewRig(t)
	o := e.delivered(t, true)
	id := e.claim(t, o.ID, 82396)
	e.decide(rmaSeller(), t, id, reject)
	e.hold(t, o.ID, id, "d-1")
	staff := scopedUser("adm-1", staffperm.DisputeView)
	row := func(ctx context.Context) *orderv1.OrderUndo {
		t.Helper()
		rows := e.list(ctx, t, o.ID).GetUndos()
		if len(rows) != 1 {
			t.Fatalf("%d rows", len(rows))
		}
		return rows[0]
	}
	u := row(staff)
	if u.GetStage() == orderv1.UndoStage_UNDO_STAGE_IN_DISPUTE || u.GetDisputeId() != "d-1" || u.GetDisputeOpenedAt() == nil ||
		!u.GetDisputeUnconfirmed() || u.GetOrderMoneyHeld() || u.GetReturnNote() != "" {
		t.Errorf("before the announcement = %v", u)
	}
	e.exec(t, `UPDATE order_dispute_holds SET confirmed_at = now() - interval '1 hour' WHERE return_id = $1`, id)
	for name, c := range map[string]struct {
		ctx         context.Context
		held, staff bool
	}{"buyer": {buyerCtxForRMA(), false, false}, "seller": {rmaSeller(), true, false}, "staff": {staff, true, true}} {
		u := row(c.ctx)
		if u.GetStage() != orderv1.UndoStage_UNDO_STAGE_IN_DISPUTE || u.GetStageAt().AsTime().After(time.Now().Add(-59*time.Minute)) ||
			u.GetDeadlineAt() != nil || u.GetCashReported() || u.GetOrderMoneyHeld() != c.held ||
			(u.GetDisputeId() != "") != c.staff || (u.GetDisputeOpenedAt() != nil) != c.staff || u.GetDisputeUnconfirmed() {
			t.Errorf("%s = %v", name, u)
		}
	}

	cash := e.delivered(t, false)
	said := e.decided(t, cash.ID, 82396)
	e.exec(t, `UPDATE order_undos SET money_state = 'seller_says_paid', money_state_at = now(), awarded_value = 5 WHERE return_id = $1`, said)
	e.hold(t, cash.ID, said, "d-2")
	e.exec(t, `UPDATE order_dispute_holds SET confirmed_at = now() WHERE return_id = $1`, said)
	got := e.list(rmaSeller(), t, cash.ID).GetUndos()[0]
	if !got.GetCashReported() || got.GetAwardedValue() != 5 || got.GetOrderMoneyHeld() {
		t.Errorf("cash = %v", got)
	}
}

func TestAPastDeadlineIsNotShownWhileAHoldWaits(t *testing.T) {
	e := newUndoViewRig(t)
	o := e.delivered(t, true)
	id := e.claim(t, o.ID, 82396)
	e.decide(rmaSeller(), t, id, reject)
	e.hold(t, o.ID, id, "d-1")
	e.exec(t, `UPDATE order_returns SET status_changed_at = now() - interval '8 days' WHERE id = $1`, id)
	if u := e.list(buyerCtxForRMA(), t, o.ID).GetUndos()[0]; u.GetDeadlineAt() != nil {
		t.Errorf("deadline = %v", u.GetDeadlineAt())
	}
}
