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
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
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
	ErrRulingWaits       = errors.New("open claims or earlier holds have what is left of the order")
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
	view, earlier := in.behindEarlierHolds(ret)
	award := FullAward(view, ret, orderv1.UndoActor_UNDO_ACTOR_DISPUTE)
	if ret.Kind == orderv1.ReturnKind_RETURN_KIND_GOODS && len(award.Lines) == 0 {
		return Award{}, nil
	}
	before := view.before(UndoAsk{})
	before.ReservedGoods, before.ReservedShipping = in.reserved(ret.ID, in.awardUnits(&award), earlier, nil)
	d, err := PlanUndo(in.Order, UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_DISPUTE, Return: &ret, Award: &award}, before)
	if err != nil {
		return Award{}, err
	}
	if d.Undo.Goods == 0 && in.Order.UndoneGoods < in.Order.GoodsPaid {
		return Award{}, nil
	}
	return Award{Goods: d.Undo.Goods, Shipping: d.Undo.Shipping, Limit: d.Undo.Value}, nil
}

func (in UndoInput) behindEarlierHolds(ret OrderReturn) (view UndoInput, earlier Holds) {
	mine := ret.Holds.Open()
	view = in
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
		earlier = append(earlier, *hold)
	}
	return view, earlier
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
	CloseDisputeHold(ctx context.Context, returnID string, reason orderv1.CaseCloseReason, note string, now time.Time) error
}

type HoldWrite struct {
	Hold           DisputeHold
	Replaces, Drop string
}

func (w HoldWrite) Apply(h Holds) Holds {
	var out Holds
	for _, d := range h {
		if d.DisputeID != w.Drop && d.DisputeID != w.Replaces {
			out = append(out, d)
		}
	}
	out = append(out, w.Hold)
	slices.SortStableFunc(out, func(a, b DisputeHold) int { return a.OpenedAt.Compare(b.OpenedAt) })
	return out
}

func PlanHold(in UndoInput, ask HoldAsk, used *DisputeHold, now time.Time) (HoldWrite, HoldAnswer, error) {
	ret := in.Claim(ask.ReturnID)
	if ret == nil || ret.OrderID != ask.OrderID || ret.BuyerID != ask.BuyerID {
		return HoldWrite{}, HoldAnswer{}, ErrReturnNotFound
	}
	if used != nil && (used.ClosedAt != nil || used.ReturnID != ask.ReturnID) {
		return HoldWrite{}, HoldAnswer{}, ErrDisputeIDTaken
	}
	if err := MayDispute(in, *ret, now); err != nil {
		return HoldWrite{}, HoldAnswer{}, err
	}
	award, err := AwardLimit(in, *ret)
	if err != nil {
		return HoldWrite{}, HoldAnswer{}, err
	}
	w := HoldWrite{Hold: DisputeHold{ReturnID: ret.ID, OrderID: ret.OrderID, OpenedAt: now}}
	if open := ret.Holds.Open(); open != nil {
		w = HoldWrite{Hold: *open, Replaces: open.DisputeID}
	}
	w.Hold.DisputeID, w.Hold.AskedAt = ask.DisputeID, now
	w.Hold.AwardGoods, w.Hold.AwardShipping = award.Goods, award.Shipping
	return w, HoldAnswer{SellerID: ret.SellerID, Award: award}, nil
}

func PlanConfirm(in UndoInput, n DisputeNews, now time.Time) (*HoldWrite, error) {
	ret := in.Claim(n.ReturnID)
	if ret == nil || ret.OrderID != n.OrderID {
		return nil, ErrReturnNotFound
	}
	var same *DisputeHold
	for i := range ret.Holds {
		if ret.Holds[i].DisputeID == n.DisputeID {
			same = &ret.Holds[i]
		}
	}
	if same != nil && (same.Version >= n.Version ||
		same.End == HoldRuledForBuyer || same.End == HoldRuledForSeller || same.End == HoldDisputeRejected || same.End == HoldCashConfirmed) {
		return nil, nil
	}
	open := ret.Holds.Open()
	if open != nil && open.ConfirmedAt != nil {
		if open.DisputeID != n.DisputeID {
			return nil, ErrDisputeOther
		}
		w := HoldWrite{Hold: *open, Replaces: open.DisputeID}
		w.Hold.Version = n.Version
		return &w, nil
	}
	if in.Order.Status == OrderStatusCancelled || !disputable(*ret) {
		return nil, nil
	}
	var w HoldWrite
	calculate := true
	switch {
	case same != nil && same.End == HoldClosedByStaff:
		w = HoldWrite{Hold: *same, Replaces: same.DisputeID}
		w.Hold.ClosedAt, w.Hold.End, w.Hold.Until = nil, "", nil
		if open != nil {
			w.Drop = open.DisputeID
		}
	case open != nil:
		w = HoldWrite{Hold: *open, Replaces: open.DisputeID}
		calculate = false
	default:
		w = HoldWrite{Hold: DisputeHold{ReturnID: ret.ID, OrderID: ret.OrderID, OpenedAt: n.At, AskedAt: n.At}}
	}
	w.Hold.DisputeID, w.Hold.ConfirmedAt, w.Hold.Version = n.DisputeID, &now, n.Version
	if calculate {
		claim := *ret
		claim.Holds = w.Apply(ret.Holds)
		award, err := AwardLimit(in, claim)
		if err != nil && !errors.Is(err, ErrUndoImpossible) {
			return nil, err
		}
		w.Hold.AwardGoods, w.Hold.AwardShipping = award.Goods, award.Shipping
	}
	return &w, nil
}

func disputable(ret OrderReturn) bool {
	if u := ret.Undo; u != nil {
		return u.MoneyState == orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES ||
			u.MoneyState == orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID
	}
	return ret.Status == ReturnStatusRejected
}

func PlanHoldClose(in UndoInput, returnID string, now time.Time) (HoldWrite, error) {
	ret := in.Claim(returnID)
	if ret == nil {
		return HoldWrite{}, ErrReturnNotFound
	}
	open := ret.Holds.Open()
	if open == nil || !HoldClosable(*open, now) {
		return HoldWrite{}, ErrHoldNotClosable
	}
	w := HoldWrite{Hold: *open, Replaces: open.DisputeID}
	w.Hold.ClosedAt, w.Hold.End = &now, HoldClosedByStaff
	var stage orderv1.UndoStage
	var claim *OrderReturn
	var start time.Time
	switch {
	case ret.Undo == nil && ret.Status == ReturnStatusRejected:
		stage, claim, start = orderv1.UndoStage_UNDO_STAGE_RETURN_REJECTED, ret, ret.StatusChangedAt
	case ret.Undo != nil && ret.Undo.MoneyState == orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID:
		stage, start = orderv1.UndoStage_UNDO_STAGE_SELLER_SAYS_PAID, ret.Undo.MoneyStateAt
	default:
		return w, nil
	}
	end := open.OpenedAt
	if stored := StageDeadline(stage, claim, ret.Undo, in.Order); stored != nil {
		end = *laterOf(&end, stored)
	}
	held := now.Sub(*laterOf(&start, &open.OpenedAt))
	until := end.Add(held)
	w.Hold.Until = &until
	return w, nil
}

func ExtendedDisputes(in UndoInput, ended string) ([]string, error) {
	without := in
	without.Claims = slices.Clone(in.Claims)
	for i := range without.Claims {
		if without.Claims[i].ID == ended {
			without.Claims[i].Status = ReturnStatusRejected
		}
	}
	return extended(in, without, ended)
}

func ExtendedDisputesByClose(in UndoInput, w HoldWrite) ([]string, error) {
	without := in
	without.Claims = slices.Clone(in.Claims)
	for i := range without.Claims {
		if without.Claims[i].ID == w.Hold.ReturnID {
			without.Claims[i].Holds = w.Apply(without.Claims[i].Holds)
		}
	}
	return extended(in, without, w.Hold.ReturnID)
}

func NothingLeftToDispute(in UndoInput, returnID string) (bool, error) {
	ret := in.Claim(returnID)
	if ret == nil {
		return false, ErrReturnNotFound
	}
	claim := *ret
	claim.Status, claim.Holds = ReturnStatusRejected, nil
	alone := in
	alone.Claims = []OrderReturn{claim}
	award, err := AwardLimit(alone, claim)
	if errors.Is(err, ErrUndoImpossible) {
		return true, nil
	}
	return err == nil && award.Limit < 1, err
}

func extended(with, without UndoInput, ended string) ([]string, error) {
	limit := func(in UndoInput, ret OrderReturn) (int64, error) {
		award, err := AwardLimit(in, ret)
		if errors.Is(err, ErrUndoImpossible) {
			return 0, nil
		}
		return award.Limit, err
	}
	var out []string
	for _, ret := range with.Claims {
		if ret.ID == ended || ret.Status != ReturnStatusRejected || ret.Undo != nil || ret.Holds.SettledSince(ret.StatusChangedAt) {
			continue
		}
		held, err := limit(with, ret)
		if err != nil {
			return nil, err
		}
		if held > 0 {
			continue
		}
		after, err := limit(without, ret)
		if err != nil {
			return nil, err
		}
		if after > 0 {
			out = append(out, ret.ID)
		}
	}
	return out, nil
}

func extendDisputes(ctx context.Context, tx pgx.Tx, in UndoInput, ended string) error {
	ids, err := ExtendedDisputes(in, ended)
	if err != nil {
		return err
	}
	return disputeAgain(ctx, tx, ids)
}

func disputeAgain(ctx context.Context, tx pgx.Tx, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `UPDATE order_returns SET dispute_again_until = GREATEST(dispute_again_until, now() + make_interval(secs => $2)), updated_at = now() WHERE id = ANY($1)`,
		ids, ReturnClaimWindow.Seconds()); err != nil {
		return fmt.Errorf("give time to dispute again: %w", err)
	}
	return nil
}

func lockHoldInput(ctx context.Context, tx pgx.Tx, returnID string) (UndoInput, error) {
	o, err := lockReturnOrder(ctx, tx, returnID)
	if err != nil {
		return UndoInput{}, err
	}
	if _, err := lockReturn(ctx, tx, returnID); err != nil {
		return UndoInput{}, err
	}
	if _, err := tx.Exec(ctx, `SELECT 1 FROM order_undos WHERE return_id = $1 FOR UPDATE`, returnID); err != nil {
		return UndoInput{}, fmt.Errorf("lock the undo of return %q: %w", returnID, err)
	}
	return readUndoInput(ctx, tx, o)
}

func checkDisputeID(ctx context.Context, tx pgx.Tx, disputeID, returnID string) error {
	var taken bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM order_dispute_holds WHERE dispute_id = $1 AND return_id <> $2)`,
		disputeID, returnID).Scan(&taken); err != nil {
		return fmt.Errorf("read hold %q: %w", disputeID, err)
	}
	if taken {
		return ErrDisputeIDTaken
	}
	return nil
}

func writeHold(ctx context.Context, tx pgx.Tx, w HoldWrite, note string) error {
	if w.Drop != "" {
		if _, err := tx.Exec(ctx, `DELETE FROM order_dispute_holds WHERE dispute_id = $1`, w.Drop); err != nil {
			return fmt.Errorf("drop hold %q: %w", w.Drop, err)
		}
	}
	h := w.Hold
	query := `INSERT INTO order_dispute_holds (dispute_id, return_id, order_id, opened_at, asked_at, award_goods, award_shipping,
		confirmed_at, closed_at, close_reason, close_note, dispute_until, dispute_version)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`
	args := []any{
		h.DisputeID, h.ReturnID, h.OrderID, h.OpenedAt, h.AskedAt, h.AwardGoods, h.AwardShipping,
		h.ConfirmedAt, h.ClosedAt, string(h.End), note, h.Until, h.Version,
	}
	if w.Replaces != "" {
		query = `UPDATE order_dispute_holds SET dispute_id = $1, return_id = $2, order_id = $3, opened_at = $4, asked_at = $5,
			award_goods = $6, award_shipping = $7, confirmed_at = $8, closed_at = $9, close_reason = $10, close_note = $11,
			dispute_until = $12, dispute_version = $13 WHERE dispute_id = $14`
		args = append(args, w.Replaces)
	}
	if _, err := tx.Exec(ctx, query, args...); err != nil {
		return fmt.Errorf("write hold %q: %w", h.DisputeID, err)
	}
	return nil
}

func (r *PostgresReturnRepository) OpenDisputeHold(ctx context.Context, ask HoldAsk, now time.Time) (HoldAnswer, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return HoldAnswer{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	in, err := lockHoldInput(ctx, tx, ask.ReturnID)
	if err != nil {
		return HoldAnswer{}, err
	}
	used := &DisputeHold{}
	err = tx.QueryRow(ctx, `SELECT return_id, closed_at FROM order_dispute_holds WHERE dispute_id = $1`, ask.DisputeID).Scan(&used.ReturnID, &used.ClosedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		used = nil
	} else if err != nil {
		return HoldAnswer{}, fmt.Errorf("read hold %q: %w", ask.DisputeID, err)
	}
	w, answer, err := PlanHold(in, ask, used, now)
	if err != nil {
		return HoldAnswer{}, err
	}
	if err := writeHold(ctx, tx, w, ""); err != nil {
		return HoldAnswer{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return HoldAnswer{}, fmt.Errorf("commit tx: %w", err)
	}
	return answer, nil
}

func (r *PostgresReturnRepository) ConfirmDispute(ctx context.Context, n DisputeNews, now time.Time) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	in, err := lockHoldInput(ctx, tx, n.ReturnID)
	if err != nil {
		return err
	}
	if err := checkDisputeID(ctx, tx, n.DisputeID, n.ReturnID); err != nil {
		return err
	}
	w, err := PlanConfirm(in, n, now)
	if err != nil || w == nil {
		return err
	}
	if err := writeHold(ctx, tx, *w, ""); err != nil {
		return err
	}
	if err := r.tellOpened(ctx, tx, in, *w, now); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

func (r *PostgresReturnRepository) tellOpened(ctx context.Context, tx pgx.Tx, in UndoInput, w HoldWrite, now time.Time) error {
	ret := *in.Claim(w.Hold.ReturnID)
	holds := w.Apply(ret.Holds)
	if ret.Holds.Shown() || !holds.Shown() {
		return nil
	}
	by := By{Role: orderv1.UndoActor_UNDO_ACTOR_BUYER, ID: in.Order.BuyerID}
	if ret.Undo != nil {
		after := *ret.Undo
		after.setHolds(holds)
		return stageWriter{r.outbox, r.progressedOutbox}.writeStageChange(ctx, tx, *ret.Undo, after, in.Order, by, now)
	}
	ret.setHolds(holds)
	return r.enqueueChanged(ctx, tx, ReturnChange{Return: ret, Previous: ret.Status, Order: in.Order, By: by, DisputeID: w.Hold.DisputeID, At: now})
}

func (r *PostgresReturnRepository) CloseDisputeHold(ctx context.Context, returnID string, reason orderv1.CaseCloseReason, note string, now time.Time) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	in, err := lockHoldInput(ctx, tx, returnID)
	if err != nil {
		return err
	}
	w, err := PlanHoldClose(in, returnID, now)
	if err != nil {
		return err
	}
	ids, err := ExtendedDisputesByClose(in, w)
	if err != nil {
		return err
	}
	if err := writeHold(ctx, tx, w, note); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE order_dispute_holds SET staff_reason = $2 WHERE dispute_id = $1`, w.Hold.DisputeID, enumtext.Of(reason)); err != nil {
		return fmt.Errorf("keep the reason of the close of hold %q: %w", w.Hold.DisputeID, err)
	}
	if err := disputeAgain(ctx, tx, ids); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}
