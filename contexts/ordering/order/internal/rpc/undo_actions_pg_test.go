package rpc_test

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

type actionState struct {
	name  string
	waits bool
	make  func(t *testing.T, e *undoViewRig) (orderID, returnID string)
}

func actionStates() []actionState {
	cash := func(set string) func(*testing.T, *undoViewRig) (string, string) {
		return func(t *testing.T, e *undoViewRig) (string, string) {
			o := e.delivered(t, false)
			id := e.decided(t, o.ID, 82396)
			if set != "" {
				e.exec(t, `UPDATE order_undos SET `+set+` WHERE return_id = $1`, id)
			}
			return o.ID, id
		}
	}
	online := func(set string) func(*testing.T, *undoViewRig) (string, string) {
		return func(t *testing.T, e *undoViewRig) (string, string) {
			o := e.delivered(t, true)
			id := e.decided(t, o.ID, 82396)
			if set != "" {
				e.exec(t, `UPDATE order_undos SET `+set+` WHERE return_id = $1`, id)
			}
			return o.ID, id
		}
	}
	claim := func(decisions ...orderv1.ReturnDecision) func(*testing.T, *undoViewRig) (string, string) {
		return func(t *testing.T, e *undoViewRig) (string, string) {
			o := e.delivered(t, true)
			id := e.claim(t, o.ID, 82396)
			for _, d := range decisions {
				e.decide(rmaSeller(), t, id, d)
			}
			return o.ID, id
		}
	}
	goodsClaim := func(paid bool, state string, decisions ...orderv1.ReturnDecision) func(*testing.T, *undoViewRig) (string, string) {
		return func(t *testing.T, e *undoViewRig) (string, string) {
			o := e.delivered(t, paid)
			id := e.claim(t, o.ID, 0)
			for _, d := range decisions {
				e.decide(rmaSeller(), t, id, d)
			}
			if state != "" {
				e.exec(t, `UPDATE order_undos SET stock_state = $2, stock_state_at = now() WHERE return_id = $1`, id, state)
				e.exec(t, `UPDATE order_undo_lines l SET restock_quantity = CASE WHEN $2 = 'written_off' THEN 0 ELSE l.quantity END
					FROM order_undos u WHERE u.id = l.undo_id AND u.return_id = $1`, id, state)
			}
			return o.ID, id
		}
	}
	goodsWithMoney := func(paid bool, set string) func(*testing.T, *undoViewRig) (string, string) {
		return func(t *testing.T, e *undoViewRig) (string, string) {
			o, id := goodsClaim(paid, "", approve, refundNow)(t, e)
			e.exec(t, `UPDATE order_undos SET `+set+` WHERE return_id = $1`, id)
			return o, id
		}
	}
	held := func(base func(*testing.T, *undoViewRig) (string, string), asked string, confirmed bool) func(*testing.T, *undoViewRig) (string, string) {
		return func(t *testing.T, e *undoViewRig) (string, string) {
			o, id := base(t, e)
			e.hold(t, o, id, "held-"+id)
			e.exec(t, `UPDATE order_dispute_holds SET opened_at = now() - $2::interval, asked_at = now() - $2::interval WHERE return_id = $1`, id, asked)
			if confirmed {
				e.exec(t, `UPDATE order_dispute_holds SET confirmed_at = now() WHERE return_id = $1`, id)
			}
			return o, id
		}
	}
	lost := func(base func(*testing.T, *undoViewRig) (string, string), set string) func(*testing.T, *undoViewRig) (string, string) {
		return func(t *testing.T, e *undoViewRig) (string, string) {
			o, id := held(base, "25 hours", true)(t, e)
			e.exec(t, `UPDATE order_dispute_holds SET closed_at = now(), `+set+` WHERE return_id = $1`, id)
			return o, id
		}
	}
	return []actionState{
		{name: "rejected, dispute lost", make: lost(claim(reject), "close_reason = 'ruled_for_seller'")},
		{name: "cash owed, dispute rejected", make: lost(cash("dispute_from = now() - interval '1 hour'"), "close_reason = 'dispute_rejected'")},
		{name: "rejected, hold closed by staff with time given back", make: lost(claim(reject),
			"confirmed_at = NULL, close_reason = 'closed_by_staff', close_note = 'n', dispute_until = now() + interval '7 days'")},
		{name: justAsked, make: held(claim(reject), "1 second", false)},
		{name: "rejected, hold of 2 minutes", make: held(claim(reject), "2 minutes", false)},
		{name: "rejected, hold of 24 hours", make: held(claim(reject), "25 hours", false)},
		{name: "rejected, in dispute", make: held(claim(reject), "25 hours", true)},
		{name: "cash owed, in dispute", make: held(cash("dispute_from = now() - interval '1 hour'"), "1 hour", true)},
		{name: "cash owed, hold of 24 hours", make: held(cash("dispute_from = now() - interval '1 hour'"), "25 hours", false)},
		{name: "says paid, in dispute", make: held(cash("money_state = 'seller_says_paid', money_state_at = now()"), "1 hour", true)},
		{name: "goods back, owed by ruling", waits: true, make: goodsWithMoney(false, "money_state = 'seller_owes_ruled'")},
		{name: "goods back, money stuck", waits: true, make: goodsWithMoney(true, "booking_state = 'booked', money_state = 'stuck'")},
		{name: "goods pending", make: goodsClaim(true, "")},
		{name: "goods approved", make: goodsClaim(true, "", approve)},
		{name: "goods back online", waits: true, make: goodsClaim(true, "", approve, refundNow)},
		{name: "goods back in cash", waits: true, make: goodsClaim(false, "", approve, refundNow)},
		{name: "goods owed", make: goodsClaim(true, "owed", approve, refundNow)},
		{name: "goods returned", make: goodsClaim(false, "returned", approve, refundNow)},
		{name: "goods written off", make: goodsClaim(true, "written_off", approve, refundNow)},
		{name: "pending", make: claim()},
		{name: "approved", make: claim(approve)},
		{name: "rejected", make: claim(reject)},
		{name: "rejected after completion", make: func(t *testing.T, e *undoViewRig) (string, string) {
			o, id := claim(reject)(t, e)
			e.exec(t, `UPDATE orders SET status = 4, return_window_ends_at = now() - interval '1 day' WHERE id = $1`, o)
			e.exec(t, `UPDATE order_returns SET status_changed_at = now() - interval '8 days' WHERE id = $1`, id)
			return o, id
		}},
		{name: "closed", make: func(t *testing.T, e *undoViewRig) (string, string) {
			o, id := claim()(t, e)
			e.exec(t, `UPDATE orders SET status = 5 WHERE id = $1`, o)
			e.exec(t, `UPDATE order_returns SET status = 7 WHERE id = $1`, id)
			return o, id
		}},
		{name: "cash owed", make: cash("")},
		{name: "cash owed late", make: cash("dispute_from = now() - interval '1 hour'")},
		{name: "says paid", make: cash("money_state = 'seller_says_paid', money_state_at = now()")},
		{name: "says paid long ago", make: cash("money_state = 'seller_says_paid', money_state_at = now() - interval '8 days'")},
		{name: "owes by ruling", make: cash("money_state = 'seller_owes_ruled'")},
		{name: "cash done", make: cash("money_state = 'cash_done'")},
		{name: "cash closed", make: cash("money_state = 'cash_closed'")},
		{name: "booking just asked", make: online("")},
		{name: "booking late", make: online("booking_state_at = now() - interval '16 minutes'")},
		{name: "refused", make: online("booking_state = 'refused', answer_code = 'above_payment'")},
		{name: "on the way", make: online("booking_state = 'booked', money_state = 'on_the_way', money_state_at = now()")},
		{name: "on the way long", make: online("booking_state = 'booked', money_state = 'on_the_way', money_state_at = now() - interval '4 days'")},
		{name: "stuck", make: online("booking_state = 'booked', money_state = 'stuck'")},
		{name: "paid", make: online("booking_state = 'booked', money_state = 'paid'")},
	}
}

const justAsked = "rejected, hold asked 1 second ago"

type actionCaller struct {
	name string
	ctx  func() context.Context
}

func actionCallers() []actionCaller {
	return []actionCaller{
		{"buyer", buyerCtxForRMA},
		{"dispute decider", func() context.Context { return scopedUser("adm-4", staffperm.DisputeView, staffperm.DisputeDecide) }},
		{"seller", rmaSeller},
		{"return decider", func() context.Context { return scopedUser("adm-1", staffperm.ReturnView, staffperm.ReturnDecide) }},
		{"refund decider", func() context.Context { return scopedUser("adm-2", staffperm.RefundView, staffperm.RefundDecide) }},
		{"viewer", func() context.Context { return scopedUser("adm-3", staffperm.ReturnView, staffperm.RefundView) }},
		{"stranger", func() context.Context { return sellerCtx("seller_2") }},
	}
}

func (r *undoViewRig) call(ctx context.Context, action orderv1.UndoAction, returnID, undoID string) error {
	var err error
	switch action {
	case orderv1.UndoAction_UNDO_ACTION_APPROVE, orderv1.UndoAction_UNDO_ACTION_REJECT, orderv1.UndoAction_UNDO_ACTION_REFUND_NOW:
		req := &orderv1.DecideReturnRequest{ReturnId: returnID, Decision: map[orderv1.UndoAction]orderv1.ReturnDecision{
			orderv1.UndoAction_UNDO_ACTION_APPROVE: approve, orderv1.UndoAction_UNDO_ACTION_REJECT: reject,
			orderv1.UndoAction_UNDO_ACTION_REFUND_NOW: refundNow,
		}[action]}
		if action == orderv1.UndoAction_UNDO_ACTION_REJECT {
			req.RejectReason = orderv1.ReturnRejectReason_RETURN_REJECT_REASON_OTHER
		}
		_, err = r.h.DecideReturn(ctx, req)
	case orderv1.UndoAction_UNDO_ACTION_REPORT_CASH_PAID:
		_, err = r.h.ReportCashPaid(ctx, &orderv1.ReportCashPaidRequest{ReturnId: returnID})
	case orderv1.UndoAction_UNDO_ACTION_CONFIRM_CASH:
		_, err = r.h.ConfirmCashReceived(ctx, &orderv1.ConfirmCashReceivedRequest{ReturnId: returnID})
	case orderv1.UndoAction_UNDO_ACTION_CLOSE_CASH:
		_, err = r.h.CloseCashClaim(ctx, &orderv1.CloseCashClaimRequest{ReturnId: returnID, Note: "n"})
	case orderv1.UndoAction_UNDO_ACTION_RETRY_BOOKING:
		_, err = r.h.RetryUndoBooking(ctx, &orderv1.RetryUndoBookingRequest{UndoId: undoID})
	case orderv1.UndoAction_UNDO_ACTION_DISPUTE:
		p, _ := auth.RequirePrincipal(ctx)
		var orderID string
		if err = r.outbox.pool.QueryRow(context.Background(), `SELECT order_id FROM order_returns WHERE id = $1`, returnID).Scan(&orderID); err != nil {
			return err
		}
		_, err = r.h.OpenDisputeHold(holder(), &orderv1.OpenDisputeHoldRequest{
			ReturnId: returnID, OrderId: orderID, DisputeId: fmt.Sprintf("dsp-%d", rigSeq.Add(1)), BuyerId: p.ID,
		})
	case orderv1.UndoAction_UNDO_ACTION_CLOSE_DISPUTE_HOLD:
		_, err = r.h.CloseDisputeHold(ctx, &orderv1.CloseDisputeHoldRequest{ReturnId: returnID, Note: "n"})
	case orderv1.UndoAction_UNDO_ACTION_RECORD_GOODS_BACK:
		_, err = r.h.RecordGoodsBack(ctx, goodsBack(returnID, r.cameBack(ctx, returnID)...))
	}
	return err
}

func (r *undoViewRig) cameBack(ctx context.Context, returnID string) []*orderv1.OrderItemUnits {
	rows, err := r.outbox.pool.Query(context.WithoutCancel(ctx), `SELECT l.order_item_id, coalesce(l.restock_quantity, l.quantity)
		FROM order_undo_lines l JOIN order_undos u ON u.id = l.undo_id WHERE u.return_id = $1`, returnID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []*orderv1.OrderItemUnits
	for rows.Next() {
		line := &orderv1.OrderItemUnits{}
		if rows.Scan(&line.OrderItemId, &line.Quantity) == nil {
			out = append(out, line)
		}
	}
	return out
}

func (r *undoViewRig) snapshot(t *testing.T, returnID string) string {
	t.Helper()
	var s string
	if err := r.outbox.pool.QueryRow(context.Background(), `SELECT r.status::text || coalesce(u.money_state, '') || coalesce(u.booking_state, '') || coalesce(u.stock_state, '')
		|| coalesce((SELECT string_agg(l.order_item_id || '=' || coalesce(l.restock_quantity::text, '-'), ',' ORDER BY l.order_item_id)
			FROM order_undo_lines l WHERE l.undo_id = u.id), '')
		|| coalesce((SELECT string_agg(h.dispute_id || h.close_reason, ',' ORDER BY h.dispute_id)
			FROM order_dispute_holds h WHERE h.return_id = r.id), '')
		FROM order_returns r LEFT JOIN order_undos u ON u.return_id = r.id WHERE r.id = $1`, returnID).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestAnActionIsOfferedExactlyWhenItIsAccepted(t *testing.T) {
	e := newUndoViewRig(t)
	writes := []orderv1.UndoAction{
		orderv1.UndoAction_UNDO_ACTION_APPROVE, orderv1.UndoAction_UNDO_ACTION_REJECT, orderv1.UndoAction_UNDO_ACTION_REFUND_NOW,
		orderv1.UndoAction_UNDO_ACTION_REPORT_CASH_PAID, orderv1.UndoAction_UNDO_ACTION_CONFIRM_CASH,
		orderv1.UndoAction_UNDO_ACTION_CLOSE_CASH, orderv1.UndoAction_UNDO_ACTION_RETRY_BOOKING,
		orderv1.UndoAction_UNDO_ACTION_RECORD_GOODS_BACK,
		orderv1.UndoAction_UNDO_ACTION_DISPUTE, orderv1.UndoAction_UNDO_ACTION_CLOSE_DISPUTE_HOLD,
	}
	recorded := []string{"goods owed", "goods returned", "goods written off"}
	sameState := map[orderv1.UndoAction]string{
		orderv1.UndoAction_UNDO_ACTION_REPORT_CASH_PAID: "seller_says_paid",
		orderv1.UndoAction_UNDO_ACTION_CONFIRM_CASH:     "cash_done",
		orderv1.UndoAction_UNDO_ACTION_CLOSE_CASH:       "cash_closed",
	}
	for _, state := range actionStates() {
		for _, caller := range actionCallers() {
			offered := func(orderID, returnID string) (*orderv1.OrderUndo, []orderv1.UndoAction) {
				res, err := e.h.ListOrderUndos(caller.ctx(), &orderv1.ListOrderUndosRequest{OrderId: orderID})
				if err != nil {
					return nil, nil
				}
				for _, u := range res.GetUndos() {
					if u.GetReturnId() == returnID {
						return u, u.GetAllowedActions()
					}
				}
				t.Fatalf("%s: no row of %s in %v", state.name, returnID, res)
				return nil, nil
			}
			for _, action := range writes {
				orderID, returnID := state.make(t, e)
				row, actions := offered(orderID, returnID)
				has := slices.Contains(actions, action)
				undoID := row.GetUndoId()
				if undoID == "" {
					undoID = "return:" + returnID
				}
				before := e.snapshot(t, returnID)
				err := e.call(caller.ctx(), action, returnID, undoID)
				at := fmt.Sprintf("%s, %s, %s (offered %v): %v", state.name, caller.name, action, has, err)
				switch {
				case state.name == justAsked && caller.name == "buyer" && action == orderv1.UndoAction_UNDO_ACTION_DISPUTE:
					if has || err != nil {
						t.Error(at)
					}
				case has && err != nil:
					t.Error(at)
				case action == orderv1.UndoAction_UNDO_ACTION_RETRY_BOOKING:
				case action == orderv1.UndoAction_UNDO_ACTION_RECORD_GOODS_BACK:
					repeats := caller.name == "seller" && slices.Contains(recorded, state.name)
					if !has && ((err == nil) != repeats || e.snapshot(t, returnID) != before) {
						t.Error(at)
					}
				case !has && err == nil:
					var money string
					_ = e.outbox.pool.QueryRow(context.Background(), `SELECT money_state FROM order_undos WHERE return_id = $1`, returnID).Scan(&money)
					if money != sameState[action] || e.snapshot(t, returnID) != before {
						t.Error(at)
					}
				case !has && e.snapshot(t, returnID) != before:
					t.Error(at)
				}
			}
			orderID, returnID := state.make(t, e)
			_, actions := offered(orderID, returnID)
			records := state.waits && caller.name == "seller"
			if slices.Contains(actions, orderv1.UndoAction_UNDO_ACTION_RECORD_GOODS_BACK) != records {
				t.Errorf("%s, %s: offered %v, want the goods back %v", state.name, caller.name, actions, records)
			}
			if slices.Contains(actions, orderv1.UndoAction_UNDO_ACTION_DISPUTE) {
				got, err := e.h.GetReturnRequest(caller.ctx(), &orderv1.GetReturnRequestRequest{Id: returnID})
				if caller.name != "buyer" || err != nil || !got.GetReturnRequest().GetCanEscalate() {
					t.Errorf("%s, %s offers a dispute: %v %v", state.name, caller.name, got, err)
				}
			}
		}
	}

	for _, state := range orderActionStates() {
		for _, caller := range actionCallers() {
			for action, write := range map[orderv1.UndoAction]func(context.Context, string) error{
				orderv1.UndoAction_UNDO_ACTION_CANCEL_ORDER: func(ctx context.Context, id string) error {
					_, err := e.h.CancelOrder(ctx, &orderv1.CancelOrderRequest{Id: id})
					return err
				},
				orderv1.UndoAction_UNDO_ACTION_REQUEST_RETURN: func(ctx context.Context, id string) error {
					in, err := e.orders.ReadUndoInput(ctx, id)
					if err != nil {
						return err
					}
					if _, err := e.h.CreateReturnRequest(ctx, claimAll(id, "broken", in.Order.Items)); err == nil {
						return nil
					}
					_, err = e.h.CreateReturnRequest(ctx, claimAmount(id, "broken", 1))
					return err
				},
			} {
				orderID := state.make(t, e)
				res, err := e.h.ListOrderUndos(caller.ctx(), &orderv1.ListOrderUndosRequest{OrderId: orderID})
				has := err == nil && slices.Contains(res.GetOrderActions(), action)
				before := e.orderSnapshot(t, orderID)
				err = write(caller.ctx(), orderID)
				at := fmt.Sprintf("%s, %s, %s (offered %v): %v", state.name, caller.name, action, has, err)
				switch {
				case has != (err == nil):
					t.Error(at)
				case !has && e.orderSnapshot(t, orderID) != before:
					t.Error(at)
				}
			}
		}
	}
}

type orderActionState struct {
	name string
	make func(t *testing.T, e *undoViewRig) string
}

func orderActionStates() []orderActionState {
	moved := func(paid bool, set string) func(*testing.T, *undoViewRig) string {
		return func(t *testing.T, e *undoViewRig) string {
			o := e.placed(t, paid)
			e.exec(t, `UPDATE orders SET `+set+` WHERE id = $1`, o.ID)
			return o.ID
		}
	}
	completed := func(ends string) func(*testing.T, *undoViewRig) string {
		return func(t *testing.T, e *undoViewRig) string {
			o := e.delivered(t, true)
			e.exec(t, `UPDATE orders SET status = 4, return_window_ends_at = now() `+ends+` WHERE id = $1`, o.ID)
			return o.ID
		}
	}
	return []orderActionState{
		{"pending", func(t *testing.T, e *undoViewRig) string { return e.placed(t, false).ID }},
		{"paid", func(t *testing.T, e *undoViewRig) string { return e.placed(t, true).ID }},
		{"on the road", moved(true, "status = 3")},
		{"delivered", func(t *testing.T, e *undoViewRig) string { return e.delivered(t, true).ID }},
		{"completed", completed("+ interval '1 day'")},
		{"completed after the window", completed("- interval '1 day'")},
		{"cancelled", func(t *testing.T, e *undoViewRig) string {
			o := e.placed(t, true)
			if _, err := e.h.CancelOrder(buyerCtxForRMA(), &orderv1.CancelOrderRequest{Id: o.ID}); err != nil {
				t.Fatal(err)
			}
			return o.ID
		}},
		{"fully refunded", func(t *testing.T, e *undoViewRig) string {
			o := e.delivered(t, true)
			e.decided(t, o.ID, 0)
			return o.ID
		}},
	}
}

func (r *undoViewRig) orderSnapshot(t *testing.T, orderID string) string {
	t.Helper()
	var s string
	if err := r.outbox.pool.QueryRow(context.Background(), `SELECT o.status::text
		|| ' ' || (SELECT count(*) FROM order_returns WHERE order_id = o.id)
		|| ' ' || (SELECT count(*) FROM order_undos WHERE order_id = o.id)
		FROM orders o WHERE o.id = $1`, orderID).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestABuyerCanAskForWhatIsLeft(t *testing.T) {
	e := newUndoViewRig(t)
	asks := func(orderID string) bool {
		return slices.Contains(e.list(buyerCtxForRMA(), t, orderID).GetOrderActions(), orderv1.UndoAction_UNDO_ACTION_REQUEST_RETURN)
	}
	rejected := e.delivered(t, true)
	e.decide(rmaSeller(), t, e.claim(t, rejected.ID, 5000), reject)
	part := e.delivered(t, true)
	e.decided(t, part.ID, 5000)
	whole := e.delivered(t, true)
	e.decided(t, whole.ID, 0)
	mind := e.delivered(t, true)
	back := e.claimed(t, claimFor(claimAll(mind.ID, "mind", mind.Items), orderv1.ReturnReason_RETURN_REASON_CHANGED_MIND))
	e.decide(rmaSeller(), t, back, approve)
	e.decide(rmaSeller(), t, back, refundNow)
	without := e.delivered(t, true)
	e.decided(t, without.ID, without.GoodsPaid)
	some := e.delivered(t, true)
	e.claim(t, some.ID, 5000)
	oneByOne := func(orderID string, item store.OrderItem) {
		for range item.Quantity {
			e.claimed(t, claimUnits(orderID, "broken", []*orderv1.OrderItemUnits{units(item, 1)}))
		}
	}
	split := e.shipped(t, store.Order{TotalAmount: 100000, Items: []store.OrderItem{{ListingID: "l", Quantity: 3, UnitPrice: 33334}}})
	oneByOne(split.ID, split.Items[0])
	free := e.shipped(t, store.Order{
		TotalAmount: 30000, ShippingFee: 30000, DiscountAmount: 100000, PlatformDiscountAmount: 100000,
		Items: []store.OrderItem{{ListingID: "l", Quantity: 2, UnitPrice: 50000}},
	})
	oneByOne(free.ID, free.Items[0])
	late := e.delivered(t, true)
	e.exec(t, `UPDATE orders SET status = 4, return_window_ends_at = now() - interval '1 day' WHERE id = $1`, late.ID)
	road := e.placed(t, true)
	e.exec(t, `UPDATE orders SET status = 3 WHERE id = $1`, road.ID)
	for name, c := range map[string]struct {
		id   string
		want bool
	}{
		"rejected": {rejected.ID, true}, "a part": {part.ID, true}, "the whole": {whole.ID, false}, "a change of mind": {mind.ID, false},
		"refunded without goods": {without.ID, false}, "claimed without goods for a part": {some.ID, true},
		"three open claims": {split.ID, false}, "paid by vouchers and all claimed": {free.ID, false},
		"late": {late.ID, false}, "on the road": {road.ID, false},
	} {
		if got := asks(c.id); got != c.want {
			t.Errorf("%s = %v", name, got)
		}
	}
}
