package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

type By struct {
	Role orderv1.UndoActor
	ID   string
}

func (b By) IsBuyer(o Order) bool {
	return b.Role == orderv1.UndoActor_UNDO_ACTOR_BUYER || b.ID != "" && b.ID == o.BuyerID
}

func (b By) IsSeller(o Order) bool {
	return b.Role == orderv1.UndoActor_UNDO_ACTOR_SELLER || b.ID != "" && b.ID == o.SellerID
}

type StageChange struct {
	Undo               Undo
	Order              Order
	Previous           orderv1.UndoStage
	PreviousMoneyState orderv1.UndoMoneyState
	By                 By
	At                 time.Time
}

type StageOutboxBuilder func(StageChange) (outbox.Row, error)

type stageWriter struct {
	outbox *outbox.Store
	build  StageOutboxBuilder
}

func (w stageWriter) writeStageChange(ctx context.Context, tx pgx.Tx, before, after Undo, o Order, by By, at time.Time) error {
	previous := StageOfUndo(before)
	if previous == StageOfUndo(after) {
		return nil
	}
	if err := tx.QueryRow(ctx, `UPDATE order_undos SET version = version + 1 WHERE id = $1 RETURNING version`, after.ID).Scan(&after.Version); err != nil {
		return fmt.Errorf("count the stage of undo %q: %w", after.ID, err)
	}
	if w.build == nil {
		return nil
	}
	row, err := w.build(StageChange{Undo: after, Order: o, Previous: previous, PreviousMoneyState: before.MoneyState, By: by, At: at})
	if err != nil {
		return fmt.Errorf("build undo progressed outbox row: %w", err)
	}
	return w.outbox.EnqueueTx(ctx, tx, row)
}

func stageOrder(ctx context.Context, q pgx.Tx, orderID string) (Order, error) {
	o := Order{ID: orderID}
	if err := q.QueryRow(ctx, `SELECT buyer_id, seller_id, payment_method, buyer_erased, seller_erased FROM orders WHERE id = $1`, orderID).
		Scan(&o.BuyerID, &o.SellerID, &o.PaymentMethod, &o.BuyerErased, &o.SellerErased); err != nil {
		return Order{}, fmt.Errorf("read the parties of order %q: %w", orderID, err)
	}
	return o, nil
}
