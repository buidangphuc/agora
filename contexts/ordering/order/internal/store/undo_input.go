package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

// UndoInput is what a decision and a quote are calculated from: the order, its claims with their undos, and all its undos.
type UndoInput struct {
	Order  Order
	Claims []OrderReturn
	Undos  []Undo
}

func readUndoInput(ctx context.Context, q rowQuerier, o Order) (UndoInput, error) {
	in := UndoInput{Order: o}
	rows, err := q.Query(ctx, `SELECT `+returnColumns+` FROM order_returns WHERE order_id = $1 ORDER BY created_at DESC, id DESC`, o.ID)
	if err != nil {
		return UndoInput{}, fmt.Errorf("read the returns of order %q: %w", o.ID, err)
	}
	if in.Claims, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (OrderReturn, error) {
		var r OrderReturn
		return r, scanReturn(row, &r)
	}); err != nil {
		return UndoInput{}, fmt.Errorf("read the returns of order %q: %w", o.ID, err)
	}
	rows, err = q.Query(ctx, `SELECT `+undoColumns+` FROM order_undos WHERE order_id = $1 ORDER BY seq`, o.ID)
	if err != nil {
		return UndoInput{}, fmt.Errorf("read the undos of order %q: %w", o.ID, err)
	}
	if in.Undos, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Undo, error) {
		var u Undo
		return u, scanUndo(row, &u)
	}); err != nil {
		return UndoInput{}, fmt.Errorf("read the undos of order %q: %w", o.ID, err)
	}
	in.attach()
	return in, nil
}

func (in *UndoInput) attach() {
	for i := range in.Claims {
		for j := range in.Undos {
			if in.Undos[j].ReturnID == in.Claims[i].ID {
				in.Claims[i].Undo = &in.Undos[j]
			}
		}
	}
}

// Claim returns the claim of the order with the id, or nil.
func (in UndoInput) Claim(id string) *OrderReturn {
	for i := range in.Claims {
		if in.Claims[i].ID == id {
			return &in.Claims[i]
		}
	}
	return nil
}

func (in UndoInput) reserved(except string, largest []ReturnStatus) (goods, shipping int64) {
	var maxGoods, maxShipping int64
	for _, r := range in.Claims {
		if r.ID == except {
			continue
		}
		if r.Status == ReturnStatusPending || r.Status == ReturnStatusApproved {
			goods, shipping = goods+r.GoodsAmount, shipping+r.ShippingAmount
		}
		if slices.Contains(largest, r.Status) {
			maxGoods, maxShipping = max(maxGoods, r.GoodsAmount), max(maxShipping, r.ShippingAmount)
		}
	}
	return max(goods, maxGoods), max(shipping, maxShipping)
}

func (in UndoInput) before(ask UndoAsk) Before {
	var before Before
	switch {
	case ask.Goodwill != nil:
		before.ReservedGoods, before.ReservedShipping = in.reserved("", goodwillReserves(in.Order))
	case ask.Return != nil:
		before.ReservedGoods, before.ReservedShipping = in.reserved(ask.Return.ID, nil)
	}
	before.GoodsClosed = slices.ContainsFunc(in.Undos, func(u Undo) bool { return u.AllGoodsUndone })
	return before
}

// Left is what of the order an ask can still take: what was paid, less what is undone and what open claims reserve.
func (in UndoInput) Left(ask UndoAsk) (goods, shipping int64) {
	before := in.before(ask)
	o := in.Order
	return max(0, o.GoodsPaid-o.UndoneGoods-before.ReservedGoods), max(0, o.ShippingPaid-o.UndoneShipping-before.ReservedShipping)
}

// PlanDecision calculates the undo that a decision would write now.
func PlanDecision(in UndoInput, ask UndoAsk) (DecidedUndo, error) {
	return PlanUndo(in.Order, ask, in.before(ask))
}

// PlanClaim gives the claim that a request of the buyer would make now; 0 asks for all that is left.
func PlanClaim(in UndoInput, amount int64, now time.Time) (OrderReturn, error) {
	o := in.Order
	if err := checkReturnable(o.Status, o.ReturnWindowEndsAt, o.ReturnsClosedAt, o.DeliveredAt, now); err != nil {
		return OrderReturn{}, err
	}
	reservedGoods, reservedShipping := in.reserved("", nil)
	goodsLeft := o.GoodsPaid - o.UndoneGoods
	amount, err := ReturnRemainder(amount, goodsLeft+o.ShippingPaid-o.UndoneShipping, reservedGoods+reservedShipping)
	if err != nil {
		return OrderReturn{}, err
	}
	ret := OrderReturn{
		OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID, Status: ReturnStatusPending, RefundAmount: amount,
	}
	ret.GoodsAmount, ret.ShippingAmount = SplitClaim(amount, goodsLeft-reservedGoods)
	return ret, nil
}

// PlanGoodwill calculates a goodwill refund: the undo and, for an order that was never paid online, the claim in cash.
func PlanGoodwill(in UndoInput, actor orderv1.UndoActor, g Goodwill, now time.Time) (DecidedUndo, *OrderReturn, error) {
	o := in.Order
	ask := UndoAsk{Actor: actor, Goodwill: &g}
	reserved := in.before(ask)
	if err := CheckGoodwill(o, g, reserved.ReservedGoods, reserved.ReservedShipping); err != nil {
		return DecidedUndo{}, nil, err
	}
	if o.PaidAt == nil {
		claim := g.Claim(o)
		claim.CreatedAt, claim.UpdatedAt, claim.StatusChangedAt = now, now, now
		ask.Return = &claim
	}
	d, err := PlanDecision(in, ask)
	if err != nil {
		return DecidedUndo{}, nil, err
	}
	if LeavesNothingToShip(o, d) {
		return DecidedUndo{}, nil, ErrCancelInstead
	}
	return d, ask.Return, nil
}

// ReadUndoInput reads an order with its claims and undos in one snapshot.
func (r *PostgresOrderRepository) ReadUndoInput(ctx context.Context, orderID string) (UndoInput, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return UndoInput{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var o Order
	if err := scanOrder(tx.QueryRow(ctx, `SELECT `+orderColumns+` FROM orders WHERE id = $1`, orderID), &o); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return UndoInput{}, ErrOrderNotFound
		}
		return UndoInput{}, fmt.Errorf("read order %q: %w", orderID, err)
	}
	return readUndoInput(ctx, tx, o)
}

// UndoReader reads what a quote and a list of undos are calculated from.
type UndoReader interface {
	ReadUndoInput(ctx context.Context, orderID string) (UndoInput, error)
}

var _ UndoReader = (*PostgresOrderRepository)(nil)
