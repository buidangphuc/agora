package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

const undoCountLimit = 1000

const ruledLateAfter = 3 * 24 * time.Hour

type WorkRow struct {
	ID, OrderID string
	Since       time.Time
	Late        bool
}

type WorkCount struct {
	Queue  orderv1.UndoQueue
	Count  int32
	Oldest *time.Time
}

type UndoWorkReader interface {
	ListUndoWork(ctx context.Context, queue orderv1.UndoQueue, after *StaffCursor, limit int, now time.Time) ([]WorkRow, error)
	CountUndoWork(ctx context.Context, queues []orderv1.UndoQueue) ([]WorkCount, error)
	ReadUndoInputs(ctx context.Context, orderIDs []string) (map[string]UndoInput, error)
}

var _ UndoWorkReader = (*PostgresOrderRepository)(nil)

type workQueue struct {
	table, where, since, late, id string
}

func olderThan(column string, d time.Duration) string {
	return fmt.Sprintf("%s <= $1::timestamptz - interval '%d seconds'", column, int64(d/time.Second))
}

const always = "$1::timestamptz IS NOT NULL"

var workQueues = func() map[orderv1.UndoQueue]workQueue {
	booking := func(s paymentv1.UndoBookingState) string {
		return fmt.Sprintf("booking_state <> '%s' AND booking_state = '%s'",
			enumtext.Of(paymentv1.UndoBookingState_UNDO_BOOKING_STATE_BOOKED), enumtext.Of(s))
	}
	money := func(s orderv1.UndoMoneyState, among ...orderv1.UndoMoneyState) string {
		words := make([]string, len(among))
		for i, a := range among {
			words[i] = "'" + enumtext.Of(a) + "'"
		}
		return fmt.Sprintf("money_state IN (%s) AND money_state = '%s'", strings.Join(words, ", "), enumtext.Of(s))
	}
	onTheWay, stuck := orderv1.UndoMoneyState_UNDO_MONEY_STATE_ON_THE_WAY, orderv1.UndoMoneyState_UNDO_MONEY_STATE_STUCK
	owes, ruled := orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES, orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED
	return map[orderv1.UndoQueue]workQueue{
		orderv1.UndoQueue_UNDO_QUEUE_WAITING_SELLER: {
			"order_returns", fmt.Sprintf("status = %d", ReturnStatusPending),
			"created_at", "COALESCE(auto_approve_at <= $1::timestamptz, false)", "id",
		},
		orderv1.UndoQueue_UNDO_QUEUE_NOT_BOOKED: {
			"order_undos", booking(paymentv1.UndoBookingState_UNDO_BOOKING_STATE_WAITING),
			"booking_state_at", olderThan("booking_state_at", UndoAnswerLate), "id",
		},
		orderv1.UndoQueue_UNDO_QUEUE_REFUSED: {
			"order_undos", booking(paymentv1.UndoBookingState_UNDO_BOOKING_STATE_REFUSED),
			"booking_state_at", always, "id",
		},
		orderv1.UndoQueue_UNDO_QUEUE_STUCK:      {"order_undos", money(stuck, onTheWay, stuck), "money_state_at", always, "id"},
		orderv1.UndoQueue_UNDO_QUEUE_ON_THE_WAY: {"order_undos", money(onTheWay, onTheWay, stuck), "money_state_at", olderThan("money_state_at", TransferLate), "id"},
		orderv1.UndoQueue_UNDO_QUEUE_SELLER_OWES: {
			"order_undos", money(owes, owes, ruled), "money_state_at",
			"COALESCE(dispute_from <= $1::timestamptz, false)", "id",
		},
		orderv1.UndoQueue_UNDO_QUEUE_OWES_RULED: {"order_undos", money(ruled, owes, ruled), "money_state_at", olderThan("money_state_at", ruledLateAfter), "id"},
		orderv1.UndoQueue_UNDO_QUEUE_IN_DISPUTE: {
			"order_dispute_holds", "closed_at IS NULL", "opened_at",
			olderThan("opened_at", DisputeLate) + " OR (confirmed_at IS NULL AND " + olderThan("opened_at", HoldUnconfirmedLate) + ")",
			"return_id",
		},
	}
}()

func undoWorkSQL(queue orderv1.UndoQueue, after bool) string {
	q := workQueues[queue]
	where := q.where
	if after {
		where += " AND (" + q.since + ", " + q.id + ") > ($3, $4)"
	}
	return fmt.Sprintf("SELECT %s, order_id, %s, %s FROM %s WHERE %s ORDER BY %s, %s LIMIT $2", q.id, q.since, q.late, q.table, where, q.since, q.id)
}

func undoCountSQL(queues []orderv1.UndoQueue) string {
	arms := make([]string, len(queues))
	for i, queue := range queues {
		q := workQueues[queue]
		arms[i] = fmt.Sprintf("SELECT %d, count(*), min(since) FROM (SELECT %s AS since FROM %s WHERE %s ORDER BY %s, %s LIMIT %d) q%d",
			queue, q.since, q.table, q.where, q.since, q.id, undoCountLimit, i)
	}
	return strings.Join(arms, " UNION ALL ")
}

func (r *PostgresOrderRepository) ListUndoWork(ctx context.Context, queue orderv1.UndoQueue, after *StaffCursor, limit int, now time.Time) ([]WorkRow, error) {
	args := []any{now, limit}
	if after != nil {
		args = append(args, after.CreatedAt, after.ID)
	}
	rows, err := r.pool.Query(ctx, undoWorkSQL(queue, after != nil), args...)
	if err != nil {
		return nil, fmt.Errorf("list queue %s: %w", queue, err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (WorkRow, error) {
		var w WorkRow
		return w, row.Scan(&w.ID, &w.OrderID, &w.Since, &w.Late)
	})
	if err != nil {
		return nil, fmt.Errorf("list queue %s: %w", queue, err)
	}
	return out, nil
}

func (r *PostgresOrderRepository) CountUndoWork(ctx context.Context, queues []orderv1.UndoQueue) ([]WorkCount, error) {
	if len(queues) == 0 {
		return nil, nil
	}
	rows, err := r.pool.Query(ctx, undoCountSQL(queues))
	if err != nil {
		return nil, fmt.Errorf("count the queues: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (WorkCount, error) {
		var c WorkCount
		return c, row.Scan(&c.Queue, &c.Count, &c.Oldest)
	})
	if err != nil {
		return nil, fmt.Errorf("count the queues: %w", err)
	}
	return out, nil
}

func (r *PostgresOrderRepository) ReadUndoInputs(ctx context.Context, orderIDs []string) (map[string]UndoInput, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `SELECT `+orderColumns+` FROM orders WHERE id = ANY($1)`, orderIDs)
	if err != nil {
		return nil, fmt.Errorf("read orders: %w", err)
	}
	orders, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Order, error) {
		var o Order
		return o, scanOrder(row, &o)
	})
	if err != nil {
		return nil, fmt.Errorf("read orders: %w", err)
	}
	rows, err = tx.Query(ctx, `SELECT `+returnColumns+` FROM order_returns WHERE order_id = ANY($1) ORDER BY created_at DESC, id DESC`, orderIDs)
	if err != nil {
		return nil, fmt.Errorf("read returns: %w", err)
	}
	claims, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (OrderReturn, error) {
		var ret OrderReturn
		return ret, scanReturn(row, &ret)
	})
	if err != nil {
		return nil, fmt.Errorf("read returns: %w", err)
	}
	rows, err = tx.Query(ctx, `SELECT `+undoColumns+` FROM order_undos WHERE order_id = ANY($1) ORDER BY order_id, seq`, orderIDs)
	if err != nil {
		return nil, fmt.Errorf("read undos: %w", err)
	}
	undos, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Undo, error) {
		var u Undo
		return u, scanUndo(row, &u)
	})
	if err != nil {
		return nil, fmt.Errorf("read undos: %w", err)
	}

	items, err := queryOrderItems(ctx, tx, `SELECT `+orderItemColumns+` FROM order_items WHERE order_id = ANY($1) ORDER BY order_id, position`, orderIDs)
	if err != nil {
		return nil, fmt.Errorf("read items: %w", err)
	}
	claimLines, err := readClaimLines(ctx, tx, `r.order_id = ANY($1)`, orderIDs)
	if err != nil {
		return nil, fmt.Errorf("read return lines: %w", err)
	}
	undoLines, err := readUndoLines(ctx, tx, `u.order_id = ANY($1)`, orderIDs)
	if err != nil {
		return nil, fmt.Errorf("read undo lines: %w", err)
	}

	holds, err := readHolds(ctx, tx, orderIDs)
	if err != nil {
		return nil, err
	}

	out := make(map[string]UndoInput, len(orders))
	for _, o := range orders {
		out[o.ID] = UndoInput{Order: o}
	}
	for _, c := range claims {
		in := out[c.OrderID]
		in.Claims = append(in.Claims, c)
		out[c.OrderID] = in
	}
	for _, u := range undos {
		in := out[u.OrderID]
		in.Undos = append(in.Undos, u)
		out[u.OrderID] = in
	}
	for _, item := range items {
		in := out[item.OrderID]
		in.Order.Items = append(in.Order.Items, item)
		out[item.OrderID] = in
	}
	for id, in := range out {
		in.addLines(claimLines, undoLines)
		in.addHolds(holds)
		in.attach()
		out[id] = in
	}
	return out, nil
}
