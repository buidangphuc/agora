package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
)

var ErrPerUserLimit = errors.New("per-user voucher limit reached")

var ErrQuotaExhausted = errors.New("voucher quota exhausted")

var ErrReservationNotBindable = errors.New("voucher reservation cannot be bound")

// ErrReservationNotFound is returned when a reservation lookup misses.
var ErrReservationNotFound = errors.New("voucher reservation not found")

// Reservation status values. A hold is created RESERVED, then finalized to
// COMMITTED (redemption counted) or freed to RELEASED.
const (
	ReservationReserved  = "reserved"
	ReservationCommitted = "committed"
	ReservationReleased  = "released"
)

// Reservation is a voucher hold created by ValidateAndReserve and closed by
// Commit/Release. It is idempotent on ReservationID (the order saga id), mirroring
// the listing service's stock reservation (ADR-0008).
type Reservation struct {
	ID             string
	ReservationID  string
	VoucherID      string
	BuyerID        string
	DiscountAmount int64
	Status         string
	ExpiresAt      time.Time
	OrderID        string
	BoundAt        time.Time
}

type ReserveGuard struct {
	PerUserLimit int
	Quota        int64
}

// ReservationRepository is the persistence seam for the voucher redemption hold.
type ReservationRepository interface {
	// Create inserts a hold. It is idempotent on ReservationID: if a row for that
	// reservation_id already exists the existing row is returned with created=false
	// and no second hold is made (so quota is never decremented twice).
	Create(ctx context.Context, r Reservation) (stored Reservation, created bool, err error)
	CreateGuarded(ctx context.Context, r Reservation, g ReserveGuard, now time.Time) (stored Reservation, created bool, err error)
	CountActiveByBuyer(ctx context.Context, voucherID, buyerID string, now time.Time) (int, error)
	CountLive(ctx context.Context, voucherID string, now time.Time) (int, error)
	// GetByReservationID fetches a hold by the caller's reservation_id.
	GetByReservationID(ctx context.Context, reservationID string) (Reservation, error)
	// UpdateStatus transitions a hold; returns ErrReservationNotFound if absent.
	UpdateStatus(ctx context.Context, reservationID, status string) error
	Commit(ctx context.Context, reservationID string, now time.Time) (bool, error)
	Release(ctx context.Context, reservationID string) (bool, error)
	Bind(ctx context.Context, reservationID, orderID string, now time.Time) error
	// Ping verifies the backing store is reachable.
	Ping(ctx context.Context) error
}

// ── Postgres implementation ──

// PostgresReservationRepository persists reservations in promotion_db.
type PostgresReservationRepository struct {
	pool            *pgxpool.Pool
	tombstoneSecret string
}

func NewPostgresReservationRepository(pool *pgxpool.Pool) *PostgresReservationRepository {
	return &PostgresReservationRepository{pool: pool}
}

func (r *PostgresReservationRepository) WithTombstoneSecret(secret string) *PostgresReservationRepository {
	r.tombstoneSecret = secret
	return r
}

const reservationInsertColumns = `id, reservation_id, voucher_id, buyer_id, discount_amount, status, expires_at`

const reservationColumns = reservationInsertColumns + `, order_id, bound_at`

const liveHoldPredicate = `status = '` + ReservationReserved + `' AND (bound_at IS NOT NULL OR expires_at > $2)`

func LiveHoldCountSQL() string { return countLiveSQL }

const countLiveSQL = `SELECT count(*) FROM voucher_reservations WHERE voucher_id = $1 AND ` + liveHoldPredicate

func scanReservation(row pgx.Row, r *Reservation) error {
	var boundAt *time.Time
	if err := row.Scan(&r.ID, &r.ReservationID, &r.VoucherID, &r.BuyerID, &r.DiscountAmount, &r.Status, &r.ExpiresAt, &r.OrderID, &boundAt); err != nil {
		return err
	}
	r.BoundAt = time.Time{}
	if boundAt != nil {
		r.BoundAt = *boundAt
	}
	return nil
}

func (r *PostgresReservationRepository) Create(ctx context.Context, res Reservation) (Reservation, bool, error) {
	if res.ID == "" {
		res.ID = NewID()
	}
	if res.Status == "" {
		res.Status = ReservationReserved
	}
	res.ExpiresAt = expiryOrDefault(res.ExpiresAt)
	// UNIQUE(reservation_id) enforces idempotency; ON CONFLICT DO NOTHING makes a
	// retried reserve a no-op. We then read the surviving row back so the caller
	// always sees the authoritative hold (its original discount).
	const ins = `INSERT INTO voucher_reservations (` + reservationInsertColumns + `)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (reservation_id) DO NOTHING`
	created := false
	err := postgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		if err := LockLiveUsers(ctx, tx, r.tombstoneSecret, res.BuyerID); err != nil {
			return err
		}
		if err := holdVoucherRow(ctx, tx, res.VoucherID); err != nil {
			return err
		}
		ct, err := tx.Exec(ctx, ins, res.ID, res.ReservationID, res.VoucherID, res.BuyerID, res.DiscountAmount, res.Status, res.ExpiresAt)
		created = err == nil && ct.RowsAffected() == 1
		return err
	})
	if err != nil {
		return Reservation{}, false, fmt.Errorf("insert reservation: %w", err)
	}
	if created {
		return res, true, nil
	}
	existing, err := r.GetByReservationID(ctx, res.ReservationID)
	if err != nil {
		return Reservation{}, false, err
	}
	return existing, false, nil
}

const defaultHoldTTL = 15 * time.Minute

func expiryOrDefault(t time.Time) time.Time {
	if t.IsZero() {
		return time.Now().Add(defaultHoldTTL)
	}
	return t
}

func (r *PostgresReservationRepository) CountActiveByBuyer(ctx context.Context, voucherID, buyerID string, now time.Time) (int, error) {
	n, err := countActive(ctx, r.pool, voucherID, buyerID, now)
	if err != nil {
		return 0, fmt.Errorf("count active holds: %w", err)
	}
	return n, nil
}

type queryRower interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func countActive(ctx context.Context, q queryRower, voucherID, buyerID string, now time.Time) (int, error) {
	const cq = `SELECT count(*) FROM voucher_reservations
		WHERE voucher_id = $1 AND buyer_id = $3
			AND (status = $4 OR (` + liveHoldPredicate + `))`
	var n int
	err := q.QueryRow(ctx, cq, voucherID, now, buyerID, ReservationCommitted).Scan(&n)
	return n, err
}

func (r *PostgresReservationRepository) CountLive(ctx context.Context, voucherID string, now time.Time) (int, error) {
	var n int
	if err := r.pool.QueryRow(ctx, countLiveSQL, voucherID, now).Scan(&n); err != nil {
		return 0, fmt.Errorf("count live holds: %w", err)
	}
	return n, nil
}

func lockVoucher(ctx context.Context, tx pgx.Tx, voucherID string) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, voucherID); err != nil {
		return fmt.Errorf("lock voucher holds: %w", err)
	}
	return nil
}

func (r *PostgresReservationRepository) CreateGuarded(ctx context.Context, res Reservation, g ReserveGuard, now time.Time) (Reservation, bool, error) {
	if res.ID == "" {
		res.ID = NewID()
	}
	if res.Status == "" {
		res.Status = ReservationReserved
	}
	res.ExpiresAt = expiryOrDefault(res.ExpiresAt)
	stored, created := res, false
	err := postgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		if err := LockLiveUsers(ctx, tx, r.tombstoneSecret, res.BuyerID); err != nil {
			return err
		}
		if err := lockVoucher(ctx, tx, res.VoucherID); err != nil {
			return err
		}
		var existing Reservation
		err := scanReservation(tx.QueryRow(ctx, `SELECT `+reservationColumns+` FROM voucher_reservations WHERE reservation_id = $1`, res.ReservationID), &existing)
		if err == nil {
			stored = existing
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("get reservation %q: %w", res.ReservationID, err)
		}
		if err := holdVoucherRow(ctx, tx, res.VoucherID); err != nil {
			return err
		}
		if g.PerUserLimit > 0 {
			n, err := countActive(ctx, tx, res.VoucherID, res.BuyerID, now)
			if err != nil {
				return fmt.Errorf("count active holds: %w", err)
			}
			if n >= g.PerUserLimit {
				return ErrPerUserLimit
			}
		}
		if g.Quota > 0 {
			const uq = `SELECT v.used, (SELECT count(*) FROM voucher_reservations r
					WHERE r.voucher_id = v.id AND ` + liveHoldPredicate + `)
				FROM vouchers v WHERE v.id = $1`
			var used, live int64
			if err := tx.QueryRow(ctx, uq, res.VoucherID, now).Scan(&used, &live); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrVoucherNotFound
				}
				return fmt.Errorf("count quota usage: %w", err)
			}
			if used+live >= g.Quota {
				return ErrQuotaExhausted
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO voucher_reservations (`+reservationInsertColumns+`) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			res.ID, res.ReservationID, res.VoucherID, res.BuyerID, res.DiscountAmount, res.Status, res.ExpiresAt); err != nil {
			return fmt.Errorf("insert reservation: %w", err)
		}
		created = true
		return nil
	})
	if err != nil {
		return Reservation{}, false, err
	}
	return stored, created, nil
}

func (r *PostgresReservationRepository) GetByReservationID(ctx context.Context, reservationID string) (Reservation, error) {
	const q = `SELECT ` + reservationColumns + ` FROM voucher_reservations WHERE reservation_id = $1`
	var res Reservation
	if err := scanReservation(r.pool.QueryRow(ctx, q, reservationID), &res); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Reservation{}, ErrReservationNotFound
		}
		return Reservation{}, fmt.Errorf("get reservation %q: %w", reservationID, err)
	}
	return res, nil
}

func (r *PostgresReservationRepository) UpdateStatus(ctx context.Context, reservationID, status string) error {
	const q = `UPDATE voucher_reservations SET status = $2, updated_at = now() WHERE reservation_id = $1`
	ct, err := r.pool.Exec(ctx, q, reservationID, status)
	if err != nil {
		return fmt.Errorf("update reservation status: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrReservationNotFound
	}
	return nil
}

func (r *PostgresReservationRepository) Commit(ctx context.Context, reservationID string, now time.Time) (bool, error) {
	committed := false
	err := postgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		const upd = `UPDATE voucher_reservations SET status = $3, updated_at = now()
			WHERE reservation_id = $1 AND ` + liveHoldPredicate + `
			RETURNING voucher_id`
		var voucherID string
		err := tx.QueryRow(ctx, upd, reservationID, now, ReservationCommitted).Scan(&voucherID)
		if err == nil {
			ct, err := tx.Exec(ctx, `UPDATE vouchers SET used = used + 1, updated_at = now() WHERE id = $1`, voucherID)
			if err != nil {
				return fmt.Errorf("increment voucher used: %w", err)
			}
			if ct.RowsAffected() == 0 {
				return ErrVoucherNotFound
			}
			committed = true
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("commit reservation: %w", err)
		}
		var status string
		if err := tx.QueryRow(ctx, `SELECT status FROM voucher_reservations WHERE reservation_id = $1`, reservationID).Scan(&status); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return fmt.Errorf("get reservation %q: %w", reservationID, err)
		}
		committed = status == ReservationCommitted
		return nil
	})
	if err != nil {
		return false, err
	}
	return committed, nil
}

func (r *PostgresReservationRepository) Release(ctx context.Context, reservationID string) (bool, error) {
	released := false
	err := postgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		var voucherID, status string
		if err := tx.QueryRow(ctx, `SELECT voucher_id, status FROM voucher_reservations WHERE reservation_id = $1 FOR UPDATE`, reservationID).Scan(&voucherID, &status); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return fmt.Errorf("get reservation %q: %w", reservationID, err)
		}
		released = true
		if status == ReservationReleased {
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE voucher_reservations SET status = $2, updated_at = now() WHERE reservation_id = $1`, reservationID, ReservationReleased); err != nil {
			return fmt.Errorf("release reservation: %w", err)
		}
		if status != ReservationCommitted {
			return nil
		}
		ct, err := tx.Exec(ctx, `UPDATE vouchers SET used = used - 1, updated_at = now() WHERE id = $1`, voucherID)
		if err != nil {
			return fmt.Errorf("decrement voucher used: %w", err)
		}
		if ct.RowsAffected() == 0 {
			return ErrVoucherNotFound
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	return released, nil
}

func (r *PostgresReservationRepository) Bind(ctx context.Context, reservationID, orderID string, now time.Time) error {
	return postgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		var voucherID string
		if err := tx.QueryRow(ctx, `SELECT voucher_id FROM voucher_reservations WHERE reservation_id = $1`, reservationID).Scan(&voucherID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrReservationNotFound
			}
			return fmt.Errorf("get reservation %q: %w", reservationID, err)
		}
		if err := lockVoucher(ctx, tx, voucherID); err != nil {
			return err
		}
		const upd = `UPDATE voucher_reservations SET order_id = $2, bound_at = $3, updated_at = now()
			WHERE reservation_id = $1 AND status = $4 AND bound_at IS NULL AND expires_at > $3`
		ct, err := tx.Exec(ctx, upd, reservationID, orderID, now, ReservationReserved)
		if err != nil {
			return fmt.Errorf("bind reservation: %w", err)
		}
		if ct.RowsAffected() == 1 {
			return nil
		}
		var cur Reservation
		if err := scanReservation(tx.QueryRow(ctx, `SELECT `+reservationColumns+` FROM voucher_reservations WHERE reservation_id = $1`, reservationID), &cur); err != nil {
			return fmt.Errorf("get reservation %q: %w", reservationID, err)
		}
		return BindOutcome(cur, orderID)
	})
}

func BindOutcome(cur Reservation, orderID string) error {
	switch {
	case cur.Status == ReservationReleased:
		return fmt.Errorf("%w: released", ErrReservationNotBindable)
	case !cur.BoundAt.IsZero() && cur.OrderID == orderID:
		return nil
	case !cur.BoundAt.IsZero():
		return fmt.Errorf("%w: bound to another order", ErrReservationNotBindable)
	case cur.Status == ReservationCommitted:
		return fmt.Errorf("%w: committed without an order", ErrReservationNotBindable)
	default:
		return fmt.Errorf("%w: expired", ErrReservationNotBindable)
	}
}

const reservationPurgeBatch = 1000

func (r *PostgresReservationRepository) PurgeReleasedAndExpired(ctx context.Context, before time.Time) (int64, error) {
	const q = `DELETE FROM voucher_reservations WHERE id IN (
			SELECT id FROM voucher_reservations
			WHERE (status = $3 AND updated_at < $1)
				OR (status = $4 AND bound_at IS NULL AND expires_at < $1)
			LIMIT $2 FOR UPDATE SKIP LOCKED)`
	var total int64
	for {
		ct, err := r.pool.Exec(ctx, q, before, reservationPurgeBatch, ReservationReleased, ReservationReserved)
		if err != nil {
			return total, fmt.Errorf("purge voucher reservations: %w", err)
		}
		total += ct.RowsAffected()
		if ct.RowsAffected() < reservationPurgeBatch {
			return total, nil
		}
	}
}

func (r *PostgresReservationRepository) Ping(ctx context.Context) error {
	return r.pool.Ping(ctx)
}

var ReservationStatuses = []string{ReservationReserved, ReservationCommitted, ReservationReleased}
