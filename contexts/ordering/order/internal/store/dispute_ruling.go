package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

const EndHoldTimeSQL = `UPDATE order_dispute_holds SET dispute_until = NULL WHERE order_id = $2 AND return_id = $1`

type RulingPlan struct {
	Done   bool
	Claim  OrderReturn
	Hold   HoldWrite
	Refund *RefundDecision
	Cash   orderv1.UndoMoneyState
	Lost   bool
	After  error
	Again  []string
}

func (p RulingPlan) Holds() Holds {
	holds := slices.Clone(p.Claim.Holds)
	for i := range holds {
		holds[i].Until = nil
	}
	return p.Hold.Apply(holds)
}

func PlanDisputeRuling(in UndoInput, r Ruling, now time.Time) (RulingPlan, error) {
	claim := in.Claim(r.ReturnID)
	if claim == nil || claim.OrderID != r.OrderID {
		return RulingPlan{}, ErrReturnNotFound
	}
	plan := RulingPlan{Claim: *claim}
	var same *DisputeHold
	for i := range claim.Holds {
		if claim.Holds[i].DisputeID == r.DisputeID {
			same = &claim.Holds[i]
		}
	}
	if same != nil && (same.Version > 0 && same.Version >= r.Version ||
		same.End == HoldRuledForBuyer || same.End == HoldRuledForSeller || same.End == HoldDisputeRejected) {
		plan.Done = true
		return plan, nil
	}
	open := claim.Holds.Open()
	if open != nil && open.ConfirmedAt != nil && open.DisputeID != r.DisputeID {
		return RulingPlan{}, ErrDisputeOther
	}
	plan.Hold = rulingHold(*claim, same, r, now)
	if in.Order.Status == OrderStatusCancelled {
		plan.After = ErrOrderCancelled
		return plan, nil
	}
	if u := claim.Undo; u != nil {
		if u.Channel == orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH {
			asked := r.At
			if same != nil {
				asked = same.AskedAt
			} else if open != nil {
				asked = open.AskedAt
			}
			plan.Cash = ruledCash(*u, r.End, asked)
			if plan.Cash == 0 && r.End == HoldDisputeRejected && u.MoneyState == orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID {
				until := now.Add(CashAnswerWindow)
				plan.Hold.Hold.Until = &until
			}
		}
		return plan, nil
	}
	if r.End != HoldRuledForBuyer {
		plan.Lost = claim.Status == ReturnStatusRejected && claim.Holds.Shown()
		var err error
		if claim.Status == ReturnStatusRejected {
			plan.Again, err = ExtendedDisputesByClose(in, plan.Hold)
		}
		return plan, err
	}
	dec := RefundDecision{Order: in.Order, Claim: *claim, By: By{Role: orderv1.UndoActor_UNDO_ACTOR_DISPUTE}, Awarded: r.Award}
	var err error
	switch claim.Status {
	case ReturnStatusRejected:
		dec.Award, err = PlanRuling(in, *claim)
	case ReturnStatusPending, ReturnStatusApproved:
		dec.Award = FullAward(in, *claim, dec.By.Role)
	default:
		return plan, nil
	}
	if errors.Is(err, ErrNoReturnableRemainder) {
		plan.After = err
		return plan, nil
	}
	if err != nil {
		return RulingPlan{}, err
	}
	if !r.Whole {
		d, err := PlanDecision(in, UndoAsk{Actor: dec.By.Role, Return: claim, Award: &dec.Award})
		if err != nil {
			return RulingPlan{}, err
		}
		dec.Award = partAward(dec.Award, r.Award, d.Undo.Goods, d.Undo.Shipping)
	}
	plan.Refund = &dec
	return plan, nil
}

func partAward(can ClaimAward, award, goods, shipping int64) ClaimAward {
	part := ClaimAward{Goods: min(award, goods), Lines: slices.Clone(can.Lines)}
	part.Shipping = min(award-part.Goods, shipping)
	for i := range part.Lines {
		part.Lines[i].CountsAsUndone = false
	}
	return part
}

func ruledCash(u Undo, end HoldEnd, asked time.Time) orderv1.UndoMoneyState {
	owes := u.MoneyState == orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES
	says := u.MoneyState == orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID
	switch {
	case end == HoldRuledForBuyer && (owes || says):
		return orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED
	case end == HoldRuledForSeller && owes:
		return orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_CLOSED
	case end == HoldRuledForSeller && says:
		return orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE
	case end == HoldDisputeRejected && says && (u.CashReportedAt == nil || !u.CashReportedAt.After(asked)):
		return orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE
	}
	return 0
}

func rulingHold(claim OrderReturn, same *DisputeHold, r Ruling, now time.Time) HoldWrite {
	open := claim.Holds.Open()
	var w HoldWrite
	switch {
	case same != nil && same.ClosedAt != nil:
		w = HoldWrite{Hold: *same, Replaces: same.DisputeID}
		if same.End == HoldClosedByStaff {
			w.Hold.End = r.End
			if open != nil {
				w.Drop = open.DisputeID
			}
		}
	case open != nil:
		w = HoldWrite{Hold: *open, Replaces: open.DisputeID}
		w.Hold.ClosedAt, w.Hold.End = &now, r.End
	default:
		w = HoldWrite{Hold: DisputeHold{ReturnID: claim.ID, OrderID: claim.OrderID, OpenedAt: r.At, AskedAt: r.At, ClosedAt: &now, End: r.End}}
	}
	w.Hold.DisputeID, w.Hold.Version, w.Hold.Until = r.DisputeID, r.Version, nil
	return w
}

func (r *PostgresReturnRepository) RuleReturn(ctx context.Context, ruling Ruling, now time.Time) (OrderReturn, bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return OrderReturn{}, false, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if ruling.End == HoldRuledForBuyer && r.codFlagRule.enabled() {
		if err := lockSellerOfReturn(ctx, tx, ruling.ReturnID); err != nil {
			return OrderReturn{}, false, err
		}
	}
	in, err := lockHoldInput(ctx, tx, ruling.ReturnID)
	if err != nil {
		return OrderReturn{}, false, err
	}
	if err := checkDisputeID(ctx, tx, ruling.DisputeID, ruling.ReturnID); err != nil {
		return OrderReturn{}, false, err
	}
	plan, err := PlanDisputeRuling(in, ruling, now)
	if err != nil {
		return OrderReturn{}, false, err
	}
	ret := plan.Claim
	if plan.Done {
		return ret, false, nil
	}
	changed, owed := false, false
	if plan.Refund != nil {
		if ret, err = r.decideRefund(ctx, tx, *plan.Refund); err != nil {
			return OrderReturn{}, false, err
		}
		changed, owed = true, ret.Undo.MoneyState == orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED
	}
	if _, err := tx.Exec(ctx, EndHoldTimeSQL, ret.ID, ret.OrderID); err != nil {
		return OrderReturn{}, false, fmt.Errorf("end the time of the holds of return %q: %w", ret.ID, err)
	}
	if err := writeHold(ctx, tx, plan.Hold, ""); err != nil {
		return OrderReturn{}, false, err
	}
	if err := disputeAgain(ctx, tx, plan.Again); err != nil {
		return OrderReturn{}, false, err
	}
	holds := plan.Holds()
	ret.setHolds(holds)
	by := By{Role: orderv1.UndoActor_UNDO_ACTOR_DISPUTE}
	switch before := plan.Claim.Undo; {
	case plan.After != nil:
	case before != nil:
		after := *before
		after.setHolds(holds)
		if plan.Cash == 0 {
			err = stageWriter{r.outbox, r.progressedOutbox}.writeStageChange(ctx, tx, *before, after, in.Order, by, now)
			ret.Undo = &after
			break
		}
		after.MoneyState = plan.Cash
		changed, owed = true, plan.Cash == orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED
		ret, err = r.writeCash(ctx, tx, in.Order, ret, *before, after, by, cashMove{CashMove: CashMove{To: plan.Cash}})
	case plan.Lost:
		err = r.enqueueChanged(ctx, tx, ReturnChange{Return: ret, Previous: ret.Status, Order: in.Order, By: by, WasDisputed: true, DisputeID: ruling.DisputeID, At: now})
	}
	if err != nil {
		return OrderReturn{}, false, err
	}
	if owed && r.codFlagRule.enabled() {
		if err := r.codFlagRule.raise(ctx, tx, ret.SellerID); err != nil {
			return OrderReturn{}, false, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return OrderReturn{}, false, fmt.Errorf("commit tx: %w", err)
	}
	if plan.After != nil {
		return OrderReturn{}, false, plan.After
	}
	return ret, changed, nil
}
