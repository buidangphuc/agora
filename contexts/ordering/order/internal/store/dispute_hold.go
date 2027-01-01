package store

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

type HoldEnd string

const (
	HoldRuledForBuyer   HoldEnd = "ruled_for_buyer"
	HoldRuledForSeller  HoldEnd = "ruled_for_seller"
	HoldDisputeRejected HoldEnd = "dispute_rejected"
	HoldCashConfirmed   HoldEnd = "cash_confirmed"
	HoldClosedByStaff   HoldEnd = "closed_by_staff"
)

const (
	DisputeLate         = 5 * 24 * time.Hour
	HoldUnconfirmedLate = 24 * time.Hour
	DisputeAgainAfter   = time.Minute
)

var (
	ErrDisputeOpen       = errors.New("a dispute about this return is open already")
	ErrDisputeNotAllowed = errors.New("this return cannot be disputed")
	ErrDisputeIDTaken    = errors.New("the dispute id stands for another hold")
	ErrDisputeOther      = errors.New("another dispute about this return is confirmed")
	ErrHoldNotClosable   = errors.New("this return has no hold that staff can close")
)

func CanEscalate(ret OrderReturn, o Order, now time.Time) bool {
	if open := ret.Holds.Open(); open != nil {
		return open.ConfirmedAt == nil
	}
	if o.ReturnsClosedAt != nil || o.Status == OrderStatusCancelled {
		return false
	}
	if until := ret.Holds.Until(); until != nil && until.After(now) {
		return true
	}
	if u := ret.Undo; u != nil {
		switch u.MoneyState {
		case orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES:
			from := owedDisputeFrom(ret.Holds, u)
			return from != nil && !now.Before(*from)
		case orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID:
			return !ret.Holds.SettledSince(u.MoneyStateAt) && now.Before(u.MoneyStateAt.Add(CashAnswerWindow))
		}
		return false
	}
	if ret.Status != ReturnStatusRejected || ret.Holds.SettledSince(ret.StatusChangedAt) {
		return false
	}
	switch o.Status {
	case OrderStatusShipped:
		return true
	case OrderStatusCompleted:
		return now.Before(ret.StatusChangedAt.Add(ReturnClaimWindow)) ||
			(o.ReturnWindowEndsAt != nil && now.Before(*o.ReturnWindowEndsAt)) ||
			(ret.DisputeAgainUntil != nil && now.Before(*ret.DisputeAgainUntil))
	}
	return false
}

func owedDisputeFrom(h Holds, u *Undo) *time.Time {
	from, rejected := u.DisputeFrom, h.RejectedAt()
	if from == nil || rejected == nil {
		return from
	}
	if again := rejected.Add(ApprovedCashGrace); again.After(*from) {
		return &again
	}
	return from
}

func AwardLimit(in UndoInput, ret OrderReturn) (Award, error) {
	if ret.Undo != nil {
		return Award{Limit: ret.Undo.Money, Fixed: true}, nil
	}
	view := in.behindEarlierHolds(ret)
	award := FullAward(view, ret, orderv1.UndoActor_UNDO_ACTOR_DISPUTE)
	if ret.Kind == orderv1.ReturnKind_RETURN_KIND_GOODS && len(award.Lines) == 0 {
		return Award{}, nil
	}
	before := view.before(UndoAsk{})
	before.ReservedGoods, before.ReservedShipping = view.reserved(ret.ID, view.awardUnits(&award), false)
	d, err := PlanUndo(in.Order, UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_DISPUTE, Return: &ret, Award: &award}, before)
	if err != nil {
		return Award{}, err
	}
	if d.Undo.Goods == 0 && in.Order.UndoneGoods < in.Order.GoodsPaid {
		return Award{}, nil
	}
	return Award{Goods: d.Undo.Goods, Shipping: d.Undo.Shipping, Limit: d.Undo.Value}, nil
}

func (in UndoInput) behindEarlierHolds(ret OrderReturn) UndoInput {
	mine := ret.Holds.Open()
	view := in
	view.Claims = slices.Clone(in.Claims)
	for i, r := range view.Claims {
		hold := r.Holds.Open()
		if r.ID == ret.ID || r.Undo != nil || hold == nil {
			continue
		}
		if mine != nil && cmp.Or(hold.OpenedAt.Compare(mine.OpenedAt), cmp.Compare(r.ID, ret.ID)) > 0 {
			continue
		}
		view.Claims[i].Status = ReturnStatusPending
		view.Claims[i].GoodsAmount, view.Claims[i].ShippingAmount = hold.AwardGoods, hold.AwardShipping
	}
	return view
}

func MayDispute(in UndoInput, ret OrderReturn, now time.Time) error {
	if ret.Holds.Shown() {
		return ErrDisputeOpen
	}
	if !CanEscalate(ret, in.Order, now) {
		return ErrDisputeNotAllowed
	}
	if ret.Undo != nil {
		return nil
	}
	award, err := AwardLimit(in, ret)
	switch {
	case errors.Is(err, ErrUndoImpossible):
		return ErrDisputeNotAllowed
	case err != nil:
		return err
	case award.Limit < 1:
		return ErrDisputeNotAllowed
	}
	return nil
}

func HoldClosable(h DisputeHold, now time.Time) bool {
	return h.ClosedAt == nil && h.ConfirmedAt == nil && now.Sub(h.OpenedAt) >= HoldUnconfirmedLate
}

type DisputeHold struct {
	DisputeID, ReturnID, OrderID string
	OpenedAt, AskedAt            time.Time
	AwardGoods, AwardShipping    int64
	ConfirmedAt, ClosedAt        *time.Time
	End                          HoldEnd
	Until                        *time.Time
	Version                      int32
}

type Holds []DisputeHold

func (h Holds) Open() *DisputeHold {
	for i := range h {
		if h[i].ClosedAt == nil {
			return &h[i]
		}
	}
	return nil
}

func (h Holds) Shown() bool {
	open := h.Open()
	return open != nil && open.ConfirmedAt != nil
}

func (h Holds) SettledSince(at time.Time) bool {
	return slices.ContainsFunc(h, func(d DisputeHold) bool {
		settled := d.End == HoldRuledForBuyer || d.End == HoldRuledForSeller || d.End == HoldDisputeRejected
		return settled && d.ClosedAt != nil && !d.ClosedAt.Before(at)
	})
}

func (h Holds) RejectedAt() *time.Time {
	return latest(h, func(d DisputeHold) *time.Time {
		if d.End != HoldDisputeRejected {
			return nil
		}
		return d.ClosedAt
	})
}

func (h Holds) Until() *time.Time {
	return latest(h, func(d DisputeHold) *time.Time { return d.Until })
}

func latest(h Holds, of func(DisputeHold) *time.Time) *time.Time {
	var out *time.Time
	for _, d := range h {
		if at := of(d); at != nil && (out == nil || at.After(*out)) {
			out = at
		}
	}
	return out
}

func readHolds(ctx context.Context, q rowQuerier, orderIDs []string) (map[string]Holds, error) {
	rows, err := q.Query(ctx, `SELECT dispute_id, return_id, order_id, opened_at, asked_at, award_goods, award_shipping,
		confirmed_at, closed_at, close_reason, dispute_until, dispute_version
		FROM order_dispute_holds WHERE order_id = ANY($1) ORDER BY return_id, opened_at`, orderIDs)
	if err != nil {
		return nil, fmt.Errorf("read the dispute holds: %w", err)
	}
	out := map[string]Holds{}
	var h DisputeHold
	var end string
	_, err = pgx.ForEachRow(rows, []any{
		&h.DisputeID, &h.ReturnID, &h.OrderID, &h.OpenedAt, &h.AskedAt, &h.AwardGoods, &h.AwardShipping,
		&h.ConfirmedAt, &h.ClosedAt, &end, &h.Until, &h.Version,
	}, func() error {
		h.End = HoldEnd(end)
		out[h.ReturnID] = append(out[h.ReturnID], h)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read the dispute holds: %w", err)
	}
	return out, nil
}

func (r *OrderReturn) setHolds(h Holds) { r.Holds, r.Disputed = h, h.Shown() }

func (u *Undo) setHolds(h Holds) { u.Holds, u.Disputed = h, h.Shown() }

func (in *UndoInput) addHolds(holds map[string]Holds) {
	for i := range in.Claims {
		in.Claims[i].setHolds(holds[in.Claims[i].ID])
	}
	for i := range in.Undos {
		in.Undos[i].setHolds(holds[in.Undos[i].ReturnID])
	}
}

type HoldAsk struct{ ReturnID, OrderID, DisputeID, BuyerID string }

type Award struct {
	Goods, Shipping int64
	Limit           int64
	Fixed           bool
}

type HoldAnswer struct {
	SellerID string
	Award    Award
}

type DisputeNews struct {
	DisputeID, OrderID, ReturnID string
	Version                      int32
	At                           time.Time
}

type Ruling struct {
	DisputeNews
	End   HoldEnd
	Award int64
	Whole bool
}

type DisputeHoldRepository interface {
	OpenDisputeHold(ctx context.Context, ask HoldAsk, now time.Time) (HoldAnswer, error)
	ConfirmDispute(ctx context.Context, n DisputeNews, now time.Time) error
	RuleReturn(ctx context.Context, r Ruling, now time.Time) (OrderReturn, bool, error)
	CloseDisputeHold(ctx context.Context, returnID, note string, now time.Time) error
}

func (r *PostgresReturnRepository) OpenDisputeHold(context.Context, HoldAsk, time.Time) (HoldAnswer, error) {
	return HoldAnswer{}, nil
}

func (r *PostgresReturnRepository) ConfirmDispute(context.Context, DisputeNews, time.Time) error {
	return nil
}

func (r *PostgresReturnRepository) CloseDisputeHold(context.Context, string, string, time.Time) error {
	return nil
}
