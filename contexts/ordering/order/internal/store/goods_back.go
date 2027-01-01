package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

type ReturnedUnits struct {
	ReservationID string
	Quantity      int32
}

type OwedStock struct {
	UndoID string
	Items  []ReturnedUnits
}

type GoodsBack struct {
	State orderv1.UndoStockState
	Owed  OwedStock
}

type GoodsBackRepository interface {
	RecordGoodsBack(ctx context.Context, returnID string, lines []ClaimLine, now time.Time) (GoodsBack, error)
	ListStockOwed(ctx context.Context, afterUndoID string, limit int) ([]OwedStock, error)
	MarkStockReturned(ctx context.Context, undoID string) error
}

var (
	stockOwedWord     = sqlWords([]string{enumtext.Of(orderv1.UndoStockState_UNDO_STOCK_STATE_OWED)})
	stockReturnedWord = sqlWords([]string{enumtext.Of(orderv1.UndoStockState_UNDO_STOCK_STATE_RETURNED)})
)

var StockOwedSQL = `SELECT u.id, i.reservation_id, l.restock_quantity
	FROM (SELECT id FROM order_undos WHERE stock_state = ` + stockOwedWord + ` AND id > $1 ORDER BY id LIMIT $2) u
	JOIN order_undo_lines l ON l.undo_id = u.id JOIN order_items i ON i.id = l.order_item_id
	WHERE l.restock_quantity > 0 ORDER BY u.id, i.reservation_id`

type restockLine struct {
	ItemID        string
	ReservationID string
	Quantity      int32
	Restock       *int32
}

// RestockOf matches the answer of a seller against the returned units of each line and gives the numbers in the order of units.
func RestockOf(units []ClaimLine, answer []ClaimLine) ([]int32, error) {
	said := make(map[string]int32, len(answer))
	for _, a := range answer {
		if _, twice := said[a.ItemID]; twice {
			return nil, fmt.Errorf("%w: a line is named twice", ErrInvalidClaim)
		}
		said[a.ItemID] = a.Quantity
	}
	if len(said) != len(units) {
		return nil, fmt.Errorf("%w: name each returned line once", ErrInvalidClaim)
	}
	out := make([]int32, len(units))
	for i, u := range units {
		n, named := said[u.ItemID]
		if !named || n < 0 || n > u.Quantity {
			return nil, fmt.Errorf("%w: name each returned line once, with 0 to its units", ErrInvalidClaim)
		}
		out[i] = n
	}
	return out, nil
}

func (r *PostgresReturnRepository) RecordGoodsBack(ctx context.Context, returnID string, lines []ClaimLine, now time.Time) (GoodsBack, error) {
	var out GoodsBack
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return out, fmt.Errorf("begin goods back: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var orderID string
	if err := tx.QueryRow(ctx, `SELECT o.id FROM orders o JOIN order_returns r ON r.order_id = o.id WHERE r.id = $1 FOR UPDATE OF o`,
		returnID).Scan(&orderID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return out, ErrReturnNotFound
		}
		return out, fmt.Errorf("lock the order of return %q: %w", returnID, err)
	}
	var undoID, stock string
	if err := tx.QueryRow(ctx, `SELECT id, stock_state FROM order_undos WHERE return_id = $1 FOR UPDATE`, returnID).Scan(&undoID, &stock); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return out, ErrReturnStatusConflict
		}
		return out, fmt.Errorf("lock the undo of return %q: %w", returnID, err)
	}
	state, _ := enumtext.Parse[orderv1.UndoStockState](stock)
	if state == orderv1.UndoStockState_UNDO_STOCK_STATE_NONE {
		return out, ErrReturnStatusConflict
	}
	rows, err := tx.Query(ctx, `SELECT l.order_item_id, i.reservation_id, l.quantity, l.restock_quantity
		FROM order_undo_lines l JOIN order_items i ON i.id = l.order_item_id WHERE l.undo_id = $1 ORDER BY i.reservation_id, i.position`, undoID)
	if err != nil {
		return out, fmt.Errorf("read the lines of undo %q: %w", undoID, err)
	}
	stored, err := pgx.CollectRows(rows, pgx.RowToStructByPos[restockLine])
	if err != nil {
		return out, fmt.Errorf("read the lines of undo %q: %w", undoID, err)
	}
	units := make([]ClaimLine, len(stored))
	for i, l := range stored {
		units[i] = ClaimLine{ItemID: l.ItemID, Quantity: l.Quantity}
	}
	restock, err := RestockOf(units, lines)
	if err != nil {
		return out, err
	}
	out.State, out.Owed.UndoID = state, undoID
	var sum int64
	for i, l := range stored {
		sum += int64(restock[i])
		if restock[i] > 0 {
			out.Owed.Items = append(out.Owed.Items, ReturnedUnits{ReservationID: l.ReservationID, Quantity: restock[i]})
		}
		if state != orderv1.UndoStockState_UNDO_STOCK_STATE_WAITING_SELLER {
			if l.Restock == nil || *l.Restock != restock[i] {
				return GoodsBack{}, ErrGoodsBackRecorded
			}
			continue
		}
		if _, err := tx.Exec(ctx, `UPDATE order_undo_lines SET restock_quantity = $3 WHERE undo_id = $1 AND order_item_id = $2`,
			undoID, l.ItemID, restock[i]); err != nil {
			return GoodsBack{}, fmt.Errorf("keep the goods back of undo %q: %w", undoID, err)
		}
	}
	if state != orderv1.UndoStockState_UNDO_STOCK_STATE_WAITING_SELLER {
		return out, nil
	}
	out.State = orderv1.UndoStockState_UNDO_STOCK_STATE_OWED
	if sum == 0 {
		out.State = orderv1.UndoStockState_UNDO_STOCK_STATE_WRITTEN_OFF
	}
	if _, err := tx.Exec(ctx, `UPDATE order_undos SET stock_state = $2, stock_state_at = $3 WHERE id = $1`,
		undoID, enumtext.Of(out.State), now); err != nil {
		return GoodsBack{}, fmt.Errorf("mark the stock of undo %q: %w", undoID, err)
	}
	if _, err := tx.Exec(ctx, `UPDATE orders SET updated_at = now() WHERE id = $1`, orderID); err != nil {
		return GoodsBack{}, fmt.Errorf("touch order %q: %w", orderID, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return GoodsBack{}, fmt.Errorf("commit goods back: %w", err)
	}
	return out, nil
}

func (r *PostgresReturnRepository) ListStockOwed(ctx context.Context, afterUndoID string, limit int) ([]OwedStock, error) {
	rows, err := r.pool.Query(ctx, StockOwedSQL, afterUndoID, limit)
	if err != nil {
		return nil, fmt.Errorf("list owed stock: %w", err)
	}
	var out []OwedStock
	var undoID string
	var item ReturnedUnits
	if _, err := pgx.ForEachRow(rows, []any{&undoID, &item.ReservationID, &item.Quantity}, func() error {
		if len(out) == 0 || out[len(out)-1].UndoID != undoID {
			out = append(out, OwedStock{UndoID: undoID})
		}
		out[len(out)-1].Items = append(out[len(out)-1].Items, item)
		return nil
	}); err != nil {
		return nil, fmt.Errorf("list owed stock: %w", err)
	}
	return out, nil
}

func (r *PostgresReturnRepository) MarkStockReturned(ctx context.Context, undoID string) error {
	if _, err := r.pool.Exec(ctx, `UPDATE order_undos SET stock_state = `+stockReturnedWord+`, stock_state_at = now() WHERE id = $1 AND stock_state = `+stockOwedWord, undoID); err != nil {
		return fmt.Errorf("mark the stock of undo %q returned: %w", undoID, err)
	}
	return nil
}
