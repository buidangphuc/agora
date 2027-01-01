package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

const HangsAfter = 14 * 24 * time.Hour

func GoodsAreGone(reason orderv1.CancelReason) bool {
	return reason == orderv1.CancelReason_CANCEL_REASON_PARCEL_LOST || reason == orderv1.CancelReason_CANCEL_REASON_PARCEL_DAMAGED
}

func (r *PostgresOrderRepository) MarkDelivered(ctx context.Context, orderID, code string, at time.Time) (bool, error) {
	tag, err := r.pool.Exec(ctx, `UPDATE orders SET delivered_at = $3, updated_at = now(),
			auto_complete_at = CASE WHEN status = $5 THEN GREATEST($3::timestamptz, now()) + make_interval(secs => $4::float8) ELSE auto_complete_at END
		WHERE id = $1 AND tracking_number = $2 AND $2 <> '' AND status = ANY($6) AND delivered_at IS NULL`,
		orderID, code, at, durSecs(r.autoCompleteAfter), int32(OrderStatusShipped), codeInts(handedOverStatuses))
	if err != nil {
		return false, fmt.Errorf("mark order %q delivered: %w", orderID, err)
	}
	return tag.RowsAffected() == 1, nil
}

func (r *PostgresOrderRepository) closeClaims(ctx context.Context, tx pgx.Tx, o Order, by By) error {
	rows, err := tx.Query(ctx, `SELECT id, status FROM order_returns WHERE order_id = $1 AND status = ANY($2) ORDER BY id FOR UPDATE`, o.ID, codeInts(openClaimStatuses))
	if err != nil {
		return fmt.Errorf("lock open claims of order %q: %w", o.ID, err)
	}
	type claim struct {
		id     string
		status ReturnStatus
	}
	var open []claim
	for rows.Next() {
		var c claim
		if err := rows.Scan(&c.id, &c.status); err != nil {
			rows.Close()
			return fmt.Errorf("scan open claim of order %q: %w", o.ID, err)
		}
		open = append(open, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read open claims of order %q: %w", o.ID, err)
	}
	var lines map[string][]ClaimLine
	if r.closedClaimOutbox != nil && len(open) > 0 {
		ids := make([]string, len(open))
		for i, c := range open {
			ids[i] = c.id
		}
		if lines, err = readClaimLines(ctx, tx, `r.id = ANY($1)`, ids); err != nil {
			return fmt.Errorf("read the lines of the open claims of order %q: %w", o.ID, err)
		}
		if len(o.Items) == 0 {
			if o.Items, err = loadOrderItems(ctx, tx, o.ID); err != nil {
				return fmt.Errorf("read the items of order %q: %w", o.ID, err)
			}
		}
	}
	for _, c := range open {
		var ret OrderReturn
		if err := scanReturn(tx.QueryRow(ctx, moveReturnSQL, c.id, int32(c.status), int32(ReturnStatusClosed), nil, ""), &ret); err != nil {
			return fmt.Errorf("close claim %q: %w", c.id, err)
		}
		if r.closedClaimOutbox == nil {
			continue
		}
		ret.Lines = lines[c.id]
		row, err := r.closedClaimOutbox(ReturnChange{Return: ret, Previous: c.status, Order: o, By: by})
		if err != nil {
			return fmt.Errorf("build return changed outbox row: %w", err)
		}
		if err := r.outbox.EnqueueTx(ctx, tx, row); err != nil {
			return err
		}
	}
	return nil
}

func writeOffStock(ctx context.Context, tx pgx.Tx, orderID string) error {
	if _, err := tx.Exec(ctx, `UPDATE order_reservations SET status = $2, updated_at = now() WHERE order_id = $1 AND status IN ($3, $4)`,
		orderID, int32(ReservationStatusWrittenOff), int32(ReservationStatusCommitted), int32(ReservationStatusReleaseFailed)); err != nil {
		return fmt.Errorf("write off stock of order %q: %w", orderID, err)
	}
	return nil
}
