package store_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func disputeHeld(t *testing.T, returns *store.PostgresReturnRepository, ret store.OrderReturn) store.DisputeNews {
	t.Helper()
	ask := store.HoldAsk{ReturnID: ret.ID, OrderID: ret.OrderID, DisputeID: uuid.NewString(), BuyerID: ret.BuyerID}
	if _, err := returns.OpenDisputeHold(t.Context(), ask, time.Now()); err != nil {
		t.Fatalf("open the hold: %v", err)
	}
	news := store.DisputeNews{DisputeID: ask.DisputeID, OrderID: ret.OrderID, ReturnID: ret.ID, Version: 1, At: time.Now()}
	if err := returns.ConfirmDispute(t.Context(), news, time.Now()); err != nil {
		t.Fatalf("confirm the dispute: %v", err)
	}
	return news
}

func daysPass(t *testing.T, pool *pgxpool.Pool, orderID string, days int) {
	t.Helper()
	for _, sql := range []string{
		`UPDATE orders SET delivered_at = delivered_at - make_interval(days => $2), return_window_ends_at = return_window_ends_at - make_interval(days => $2) WHERE id = $1`,
		`UPDATE order_returns SET status_changed_at = status_changed_at - make_interval(days => $2) WHERE order_id = $1`,
		`UPDATE order_undos SET money_state_at = money_state_at - make_interval(days => $2), cash_reported_at = cash_reported_at - make_interval(days => $2),
			dispute_from = dispute_from - make_interval(days => $2) WHERE order_id = $1`,
		`UPDATE order_dispute_holds SET opened_at = opened_at - make_interval(days => $2), asked_at = asked_at - make_interval(days => $2),
			confirmed_at = confirmed_at - make_interval(days => $2) WHERE order_id = $1`,
	} {
		mustExec(t, pool, sql, orderID, days)
	}
}

func TestAnOpenDisputeStopsTheRelease(t *testing.T) {
	pool, orders, returns := closingRepos(t)
	orderID := completedOrder(t, pool, orders, time.Now().Add(48*time.Hour))
	ret, err := claimAmount(t.Context(), returns, store.OrderReturn{OrderID: orderID, BuyerID: "buyer_p", SellerID: "s1", Reason: "broken", RefundAmount: 1000}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if ret, err = returns.TransitionReturn(t.Context(), ret.ID, store.ReturnStatusPending, store.ReturnStatusRejected, bySeller); err != nil {
		t.Fatal(err)
	}
	daysPass(t, pool, orderID, 6)
	dispute := disputeHeld(t, returns, ret)
	daysPass(t, pool, orderID, 2)

	for _, now := range []time.Time{time.Now(), time.Now().AddDate(0, 0, 22)} {
		if err := closeAll(t.Context(), returns, now); err != nil {
			t.Fatal(err)
		}
		if n := closedEvents(t, pool, orderID); n != 0 {
			t.Fatalf("the order with an open dispute was released %d times", n)
		}
		if n := countRows(t, pool, `SELECT count(*) FROM orders WHERE id = $1 AND returns_closed_at IS NOT NULL`, orderID); n != 0 {
			t.Fatal("the order with an open dispute has returns_closed_at")
		}
	}

	ruling := store.Ruling{DisputeNews: dispute, End: store.HoldRuledForSeller}
	ruling.Version, ruling.At = 2, time.Now()
	if _, _, err := returns.RuleReturn(t.Context(), ruling, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := closeAll(t.Context(), returns, time.Now()); err != nil {
		t.Fatal(err)
	}
	if n := closedEvents(t, pool, orderID); n != 1 {
		t.Fatalf("releases after the ruling for the seller = %d, want 1", n)
	}
}

func TestARulingAfterDaySevenStillChangesTheCash(t *testing.T) {
	r, ret := newCashRig(t)
	mustExec(t, r.pool, `UPDATE orders SET status = $2, delivered_at = now(), return_window_ends_at = now() + interval '1 day' WHERE id = $1`,
		ret.OrderID, store.OrderStatusCompleted)
	reported, err := r.returns.ReportCashPaid(t.Context(), ret.ID, store.By{})
	if err != nil {
		t.Fatal(err)
	}
	daysPass(t, r.pool, ret.OrderID, 6)
	dispute := disputeHeld(t, r.returns, ret)
	daysPass(t, r.pool, ret.OrderID, 2)

	due, err := r.returns.ListReportedCash(t.Context(), time.Now().Add(-store.CashAnswerWindow), 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range due {
		if _, err := r.returns.FinishReportedCash(t.Context(), id); err != nil && !errors.Is(err, store.ErrReturnStatusConflict) {
			t.Fatal(err)
		}
	}
	r.wantCash(ret.ID, orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID)

	ruling := store.Ruling{DisputeNews: dispute, End: store.HoldRuledForBuyer, Award: reported.Undo.Money + reported.Undo.Xu, Whole: true}
	ruling.Version, ruling.At = 2, time.Now()
	if _, changed, err := r.returns.RuleReturn(t.Context(), ruling, time.Now()); err != nil || !changed {
		t.Fatalf("ruling = %v, %v", changed, err)
	}
	r.wantCash(ret.ID, orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED)
	ruled, err := r.returns.GetReturn(t.Context(), ret.ID)
	if err != nil {
		t.Fatal(err)
	}
	if ruled.Undo.Money != reported.Undo.Money || ruled.Undo.Xu != reported.Undo.Xu {
		t.Errorf("the ruling moved the amounts to %d and %d xu", ruled.Undo.Money, ruled.Undo.Xu)
	}
	var byDispute []*orderv1.UndoProgressed
	for _, raw := range r.progressed(ret.OrderID) {
		if raw.GetActor() == orderv1.UndoActor_UNDO_ACTOR_DISPUTE && raw.GetPreviousStage() == orderv1.UndoStage_UNDO_STAGE_IN_DISPUTE &&
			raw.GetStage() == orderv1.UndoStage_UNDO_STAGE_SELLER_OWES_RULED {
			byDispute = append(byDispute, raw)
		}
	}
	if len(byDispute) != 1 {
		t.Errorf("UndoProgressed of the ruling = %d, want 1", len(byDispute))
	}
	if _, err := r.returns.ReportCashPaid(t.Context(), ret.ID, store.By{}); !errors.Is(err, store.ErrReturnStatusConflict) {
		t.Errorf("a report of ruled cash = %v", err)
	}
}
