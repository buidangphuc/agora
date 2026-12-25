package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
	"github.com/buidangphuc/agora/packages/go/pkg/vntime"
)

const (
	XuHoldTTL = 15 * time.Minute

	xuReturnDays = 30

	xuHeld   = "HELD"
	xuBound  = "BOUND"
	xuClosed = "CLOSED"
)

var (
	ErrXuShort        = errors.New("not enough xu")
	ErrXuHoldMismatch = errors.New("checkout or order already holds other xu")
	ErrXuHoldEnded    = errors.New("xu hold ended")
	ErrXuHoldNotFound = errors.New("xu hold not found")
)

type XuShare struct {
	OrderID string
	Amount  int64
}

type XuHoldTarget struct {
	CheckoutID string
	OrderID    string
}

type xuHold struct {
	OrderID   string
	UserID    string
	Amount    int64
	Returned  int64
	State     string
	ExpiresAt time.Time
}

func (h xuHold) endedAt(now time.Time) bool {
	return h.State == xuClosed || (h.State == xuHeld && !h.ExpiresAt.After(now))
}

const selectXuHolds = `SELECT order_id, user_id, amount, returned, state, expires_at FROM xu_holds
	WHERE ($1 <> '' AND checkout_id = $1) OR ($2 <> '' AND order_id = $2) ORDER BY order_id`

func readXuHolds(ctx context.Context, tx pgx.Tx, target XuHoldTarget, lock string) ([]xuHold, error) {
	rows, err := tx.Query(ctx, selectXuHolds+lock, target.CheckoutID, target.OrderID)
	if err != nil {
		return nil, fmt.Errorf("select xu holds: %w", err)
	}
	holds, err := pgx.CollectRows(rows, pgx.RowToStructByPos[xuHold])
	if err != nil {
		return nil, fmt.Errorf("read xu holds: %w", err)
	}
	return holds, nil
}

func lockXuHolds(ctx context.Context, tx pgx.Tx, target XuHoldTarget) ([]xuHold, error) {
	holds, err := readXuHolds(ctx, tx, target, "")
	if err != nil || len(holds) == 0 {
		return nil, err
	}
	if user := holds[0].UserID; user != "" {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM xu_accounts WHERE user_id = $1 FOR UPDATE`, user); err != nil {
			return nil, fmt.Errorf("lock xu account: %w", err)
		}
	}
	return readXuHolds(ctx, tx, target, " FOR UPDATE")
}

func (r *PostgresXuRepository) Hold(ctx context.Context, checkoutID, userID string, shares []XuShare, now time.Time) (int64, error) {
	wanted := slices.DeleteFunc(slices.Clone(shares), func(s XuShare) bool { return s.Amount == 0 })
	var total int64
	for _, s := range wanted {
		total += s.Amount
	}
	err := postgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		if _, err := openXuAccount(ctx, tx, r.tombstoneSecret, userID); err != nil {
			return err
		}
		stored, err := readXuHolds(ctx, tx, XuHoldTarget{CheckoutID: checkoutID}, "")
		if err != nil {
			return err
		}
		if len(stored) > 0 {
			return sameXuHolds(stored, userID, wanted)
		}
		if total == 0 {
			return nil
		}
		return takeXu(ctx, tx, checkoutID, userID, wanted, total, now)
	})
	if err != nil {
		return 0, err
	}
	return total, nil
}

func sameXuHolds(stored []xuHold, userID string, wanted []XuShare) error {
	if len(stored) != len(wanted) {
		return ErrXuHoldMismatch
	}
	for _, s := range wanted {
		if !slices.ContainsFunc(stored, func(h xuHold) bool {
			return h.OrderID == s.OrderID && h.Amount == s.Amount && h.UserID == userID
		}) {
			return ErrXuHoldMismatch
		}
	}
	return nil
}

type xuLotRest struct {
	ID        string
	Remaining int64
}

func takeXu(ctx context.Context, tx pgx.Tx, checkoutID, userID string, shares []XuShare, total int64, now time.Time) error {
	rows, err := tx.Query(ctx, `SELECT id, remaining FROM xu_lots
		WHERE user_id = $1 AND remaining > 0 AND expires_at > $2 ORDER BY expires_at, id FOR UPDATE`, userID, now)
	if err != nil {
		return fmt.Errorf("lock xu lots: %w", err)
	}
	lots, err := pgx.CollectRows(rows, pgx.RowToStructByPos[xuLotRest])
	if err != nil {
		return fmt.Errorf("read xu lots: %w", err)
	}
	var balance int64
	for _, l := range lots {
		balance += l.Remaining
	}
	if balance < total {
		return ErrXuShort
	}
	for _, s := range shares {
		if err := insertXuHold(ctx, tx, checkoutID, userID, s, now); err != nil {
			return err
		}
		for need := s.Amount; need > 0; {
			lot := &lots[0]
			take := min(need, lot.Remaining)
			if err := takeFromXuLot(ctx, tx, s.OrderID, lot.ID, take); err != nil {
				return err
			}
			need -= take
			if lot.Remaining -= take; lot.Remaining == 0 {
				lots = lots[1:]
			}
		}
	}
	return nil
}

func insertXuHold(ctx context.Context, tx pgx.Tx, checkoutID, userID string, s XuShare, now time.Time) error {
	if _, err := tx.Exec(ctx, `INSERT INTO xu_holds (order_id, checkout_id, user_id, amount, state, expires_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`, s.OrderID, checkoutID, userID, s.Amount, xuHeld, now.Add(XuHoldTTL), now); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return ErrXuHoldMismatch
		}
		return fmt.Errorf("insert xu hold: %w", err)
	}
	return addXuEntry(ctx, tx, userID, XuSpend, -s.Amount, s.OrderID, now)
}

func takeFromXuLot(ctx context.Context, tx pgx.Tx, orderID, lotID string, amount int64) error {
	if _, err := tx.Exec(ctx, `UPDATE xu_lots SET remaining = remaining - $2 WHERE id = $1`, lotID, amount); err != nil {
		return fmt.Errorf("take xu from a lot: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO xu_hold_lots (order_id, lot_id, amount) VALUES ($1, $2, $3)`, orderID, lotID, amount); err != nil {
		return fmt.Errorf("record the lot of an xu hold: %w", err)
	}
	return nil
}

func (r *PostgresXuRepository) Bind(ctx context.Context, checkoutID string, now time.Time) error {
	return postgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		holds, err := lockXuHolds(ctx, tx, XuHoldTarget{CheckoutID: checkoutID})
		if err != nil {
			return err
		}
		if len(holds) == 0 {
			return ErrXuHoldNotFound
		}
		if slices.ContainsFunc(holds, func(h xuHold) bool { return h.endedAt(now) }) {
			return ErrXuHoldEnded
		}
		if _, err := tx.Exec(ctx, `UPDATE xu_holds SET state = $2 WHERE checkout_id = $1`, checkoutID, xuBound); err != nil {
			return fmt.Errorf("bind xu holds: %w", err)
		}
		return nil
	})
}

func (r *PostgresXuRepository) Release(ctx context.Context, target XuHoldTarget, now time.Time) (int64, error) {
	return r.closeHolds(ctx, target, now, func(xuHold) bool { return true })
}

func (r *PostgresXuRepository) closeHolds(ctx context.Context, target XuHoldTarget, now time.Time, due func(xuHold) bool) (int64, error) {
	var released int64
	err := postgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		released = 0
		holds, err := lockXuHolds(ctx, tx, target)
		if err != nil {
			return err
		}
		for _, h := range holds {
			if h.State == xuClosed || !due(h) {
				continue
			}
			if h.UserID != "" {
				if err := returnXu(ctx, tx, h, h.Amount-h.Returned, now); err != nil {
					return err
				}
				released += h.Amount - h.Returned
			}
			if _, err := tx.Exec(ctx, `UPDATE xu_holds SET state = $2 WHERE order_id = $1`, h.OrderID, xuClosed); err != nil {
				return fmt.Errorf("close xu hold: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return released, nil
}

type xuHoldLot struct {
	LotID     string
	Kind      XuKind
	Rest      int64
	ExpiresAt time.Time
}

func returnXu(ctx context.Context, tx pgx.Tx, h xuHold, amount int64, now time.Time) error {
	if amount <= 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `SELECT l.id, l.kind, hl.amount - hl.returned, l.expires_at
		FROM xu_hold_lots hl JOIN xu_lots l ON l.id = hl.lot_id
		WHERE hl.order_id = $1 AND hl.amount > hl.returned ORDER BY l.expires_at DESC, l.id DESC FOR UPDATE OF l`, h.OrderID)
	if err != nil {
		return fmt.Errorf("lock the lots of an xu hold: %w", err)
	}
	lots, err := pgx.CollectRows(rows, pgx.RowToStructByPos[xuHoldLot])
	if err != nil {
		return fmt.Errorf("read the lots of an xu hold: %w", err)
	}
	var renewed, lost int64
	left := amount
	for _, lot := range lots {
		give := min(left, lot.Rest)
		if give == 0 {
			break
		}
		left -= give
		if _, err := tx.Exec(ctx, `UPDATE xu_hold_lots SET returned = returned + $3 WHERE order_id = $1 AND lot_id = $2`, h.OrderID, lot.LotID, give); err != nil {
			return fmt.Errorf("record returned xu: %w", err)
		}
		switch {
		case lot.ExpiresAt.After(now):
			if _, err := tx.Exec(ctx, `UPDATE xu_lots SET remaining = remaining + $2 WHERE id = $1`, lot.LotID, give); err != nil {
				return fmt.Errorf("return xu to a lot: %w", err)
			}
		case lot.Kind == XuReturn:
			lost += give
		default:
			renewed += give
		}
	}
	if left > 0 {
		return fmt.Errorf("xu hold %s: its lots miss %d xu", h.OrderID, left)
	}
	ref := h.OrderID + ":" + strconv.FormatInt(h.Returned, 10)
	if err := addXuEntry(ctx, tx, h.UserID, XuReturn, amount, ref, now); err != nil {
		return err
	}
	if lost > 0 {
		if err := addXuEntry(ctx, tx, h.UserID, XuExpire, -lost, ref, now); err != nil {
			return err
		}
	}
	if renewed > 0 {
		if _, err := tx.Exec(ctx, `INSERT INTO xu_lots (id, user_id, kind, source_id, amount, remaining, earned_at, expires_at)
			VALUES ($1, $2, $3, $4, $5, $5, $6, $7)`, NewID(), h.UserID, XuReturn, ref, renewed, now, xuReturnExpiry(now)); err != nil {
			return fmt.Errorf("insert return lot: %w", err)
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE xu_holds SET returned = returned + $2 WHERE order_id = $1`, h.OrderID, amount); err != nil {
		return fmt.Errorf("record the return of an xu hold: %w", err)
	}
	return nil
}

func xuReturnExpiry(now time.Time) time.Time {
	return vntime.Day(now).AddDate(0, 0, xuReturnDays).Add(xuLastSecondOfDay - vntime.Offset)
}

func (r *PostgresXuRepository) ExpireHolds(ctx context.Context, now time.Time) (int, error) {
	total := 0
	for {
		rows, err := r.pool.Query(ctx, `SELECT DISTINCT checkout_id FROM xu_holds WHERE state = $1 AND expires_at <= $2 LIMIT $3`, xuHeld, now, xuSweepBatch)
		if err != nil {
			return total, fmt.Errorf("select ended xu holds: %w", err)
		}
		checkouts, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return total, fmt.Errorf("read ended xu holds: %w", err)
		}
		for _, id := range checkouts {
			if _, err := r.closeHolds(ctx, XuHoldTarget{CheckoutID: id}, now, func(h xuHold) bool { return h.endedAt(now) }); err != nil {
				return total, err
			}
			total++
		}
		if len(checkouts) < xuSweepBatch {
			return total, nil
		}
	}
}
