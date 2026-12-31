package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

type Goodwill struct {
	RefundID        string
	Goods, Shipping int64
	Note            string
	BorneBy         orderv1.UndoBearer
}

func (g Goodwill) UndoID() string { return "rpc:" + g.RefundID }

func (g Goodwill) Bearer() orderv1.UndoBearer {
	if g.BorneBy == orderv1.UndoBearer_UNDO_BEARER_UNSPECIFIED {
		return orderv1.UndoBearer_UNDO_BEARER_SELLER
	}
	return g.BorneBy
}

// Claim is the return that carries the cash of a goodwill refund of an order that was never paid online.
func (g Goodwill) Claim(o Order) OrderReturn {
	ret := OrderReturn{
		OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID, Status: ReturnStatusRefundDecided,
		RefundAmount: g.Goods + g.Shipping, GoodsAmount: g.Goods, ShippingAmount: g.Shipping,
		Kind: orderv1.ReturnKind_RETURN_KIND_REFUND_ONLY,
	}
	PrepareReturn(&ret, 0)
	return ret
}

// Repeats tells whether u is the refund that g asks for, on the order orderID.
func (g Goodwill) Repeats(u Undo, orderID string) bool {
	return u.OrderID == orderID && u.Goods == g.Goods && u.Shipping == g.Shipping && u.BorneBy == g.Bearer()
}

// goodwillReserves adds to the open returns those that a goodwill refund of o may not take from either: a ruling can
// still make the seller owe the cash of a rejected return, and order does not know which of them are disputed.
func goodwillReserves(o Order) []ReturnStatus {
	if o.PaidAt == nil {
		return []ReturnStatus{ReturnStatusRejected}
	}
	return nil
}

// GoodwillLeft refuses a goodwill refund above what is left without the open returns.
type GoodwillLeft struct{ Goods, Shipping int64 }

// Unwrap makes every GoodwillLeft match ErrRefundAboveRest.
func (e *GoodwillLeft) Unwrap() error { return ErrRefundAboveRest }

func (e *GoodwillLeft) Error() string {
	return fmt.Sprintf("goodwill refund above what is left: %d goods and %d shipping", e.Goods, e.Shipping)
}

var (
	ErrRefundAboveRest    = errors.New("the refund is above what is left of the order")
	ErrRefundIDTaken      = errors.New("refund id already used for another refund")
	ErrOrderNotRefundable = errors.New("the buyer has not paid this order")
	ErrCancelInstead      = errors.New("nothing of the order would be left; cancel it")
)

// CheckGoodwill refuses a goodwill refund that the order does not allow before it is planned.
func CheckGoodwill(o Order, g Goodwill, reservedGoods, reservedShipping int64) error {
	paid := o.PaidAt != nil && (o.Status == OrderStatusPaid || o.Status == OrderStatusShipped || o.Status == OrderStatusCompleted) ||
		o.PaidAt == nil && o.Status == OrderStatusCompleted
	if !paid {
		return ErrOrderNotRefundable
	}
	goods := max(0, o.GoodsPaid-o.UndoneGoods-reservedGoods)
	shipping := max(0, o.ShippingPaid-o.UndoneShipping-reservedShipping)
	if g.Goods > goods || g.Shipping > shipping {
		return &GoodwillLeft{Goods: goods, Shipping: shipping}
	}
	return nil
}

// LeavesNothingToShip tells whether the planned goodwill refund must be a cancel instead.
func LeavesNothingToShip(o Order, d DecidedUndo) bool {
	return o.Status == OrderStatusPaid && (d.Undo.AllGoodsUndone || o.GoodsPaid == 0 && d.ShippingUndone == o.ShippingPaid)
}

func (r *PostgresReturnRepository) RefundGoodwill(ctx context.Context, orderID string, actor orderv1.UndoActor, g Goodwill, now time.Time) (Undo, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Undo{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var o Order
	if err := scanOrder(tx.QueryRow(ctx, `SELECT `+orderColumns+` FROM orders WHERE id = $1 FOR UPDATE`, orderID), &o); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Undo{}, ErrOrderNotFound
		}
		return Undo{}, fmt.Errorf("lock order %q: %w", orderID, err)
	}
	if o.Items, err = loadOrderItems(ctx, tx, o.ID); err != nil {
		return Undo{}, fmt.Errorf("load items of order %q: %w", o.ID, err)
	}

	var applied Undo
	err = scanUndo(tx.QueryRow(ctx, `SELECT `+undoColumns+` FROM order_undos WHERE id = $1`, g.UndoID()), &applied)
	switch {
	case err == nil && g.Repeats(applied, o.ID):
		return applied, nil
	case err == nil:
		return Undo{}, ErrRefundIDTaken
	case !errors.Is(err, pgx.ErrNoRows):
		return Undo{}, fmt.Errorf("read undo %q: %w", g.UndoID(), err)
	}

	reservedGoods, reservedShipping, err := reservedAmounts(ctx, tx, o.ID, "", goodwillReserves(o)...)
	if err != nil {
		return Undo{}, err
	}
	if err := CheckGoodwill(o, g, reservedGoods, reservedShipping); err != nil {
		return Undo{}, err
	}
	ask := UndoAsk{Actor: actor, Goodwill: &g}
	if o.PaidAt == nil {
		claim := g.Claim(o)
		claim.CreatedAt, claim.UpdatedAt, claim.StatusChangedAt = now, now, now
		if _, err := tx.Exec(ctx, insertReturnSQL, insertReturnArgs(claim)...); err != nil {
			return Undo{}, fmt.Errorf("insert the claim of order %q: %w", o.ID, err)
		}
		ask.Return = &claim
	}
	d, err := undoWriter{r.outbox, r.undoOutbox}.decideUndo(ctx, tx, o, ask)
	if err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.ConstraintName == "order_undos_pkey" {
			return Undo{}, ErrRefundIDTaken
		}
		return Undo{}, err
	}
	if LeavesNothingToShip(o, d) {
		return Undo{}, ErrCancelInstead
	}
	if r.listingSalesOutbox != nil && d.Undo.AllGoodsUndone {
		if err := r.reverseSales(ctx, tx, o); err != nil {
			return Undo{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Undo{}, fmt.Errorf("commit tx: %w", err)
	}
	return d.Undo, nil
}
