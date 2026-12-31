package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
	"github.com/buidangphuc/agora/packages/go/pkg/vntime"
)

type XuKind string

const (
	XuCheckIn  XuKind = "CHECK_IN"
	XuReferral XuKind = "REFERRAL"
	XuExpire   XuKind = "EXPIRE"
	XuSpend    XuKind = "SPEND"
	XuReturn   XuKind = "RETURN"
)

const (
	xuExpiryMonths    = 12
	xuSweepBatch      = 100
	xuReportWindow    = 30 * 24 * time.Hour
	xuLastSecondOfDay = 24*time.Hour - time.Second
)

type XuEarning struct {
	UserID   string
	Kind     XuKind
	SourceID string
	Amount   int64
	EarnedAt time.Time
}

type XuAccount struct {
	Balance      int64
	Streak       int32
	LastCheckIn  time.Time
	NextExpiryAt time.Time
	NextExpiryXu int64
}

type XuEntry struct {
	ID        string
	Kind      XuKind
	Amount    int64
	CreatedAt time.Time
	OrderID   string
}

type XuCursor struct {
	CreatedAt time.Time
	ID        string
}

type XuEarned struct {
	Kind   XuKind
	Amount int64
}

type XuLiability struct {
	Open     int64
	Expiring int64
	Earned   []XuEarned
	Held     int64
	Spent    int64
	Returned int64
	Expired  int64
}

func XuExpiry(earned time.Time) time.Time {
	day := vntime.Day(earned)
	month := time.Date(day.Year(), day.Month()+xuExpiryMonths, 1, 0, 0, 0, 0, time.UTC)
	lastDay := month.AddDate(0, 1, -1).Day()
	return month.AddDate(0, 0, min(day.Day(), lastDay)-1).Add(xuLastSecondOfDay - vntime.Offset)
}

type PostgresXuRepository struct {
	pool            *pgxpool.Pool
	tombstoneSecret string
}

func NewPostgresXuRepository(pool *pgxpool.Pool) *PostgresXuRepository {
	return &PostgresXuRepository{pool: pool}
}

func (r *PostgresXuRepository) WithTombstoneSecret(secret string) *PostgresXuRepository {
	r.tombstoneSecret = secret
	return r
}

type xuCheckInState struct {
	streak  int32
	lastDay time.Time
}

func openXuAccount(ctx context.Context, tx pgx.Tx, secret, userID string) (xuCheckInState, error) {
	if err := LockLiveUsers(ctx, tx, secret, userID); err != nil {
		return xuCheckInState{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO xu_accounts (user_id) VALUES ($1) ON CONFLICT DO NOTHING`, userID); err != nil {
		return xuCheckInState{}, fmt.Errorf("create xu account: %w", err)
	}
	var s xuCheckInState
	var last *time.Time
	if err := tx.QueryRow(ctx, `SELECT streak, last_checkin FROM xu_accounts WHERE user_id = $1 FOR UPDATE`, userID).Scan(&s.streak, &last); err != nil {
		return xuCheckInState{}, fmt.Errorf("lock xu account: %w", err)
	}
	if last != nil {
		s.lastDay = *last
	}
	return s, nil
}

func addXuLot(ctx context.Context, tx pgx.Tx, e XuEarning, now time.Time) (bool, error) {
	ct, err := tx.Exec(ctx, `INSERT INTO xu_lots (id, user_id, kind, source_id, amount, remaining, earned_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, $5, $6, $7) ON CONFLICT (kind, source_id) DO NOTHING`,
		NewID(), e.UserID, e.Kind, e.SourceID, e.Amount, e.EarnedAt, XuExpiry(e.EarnedAt))
	if err != nil {
		return false, fmt.Errorf("insert xu lot: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return false, nil
	}
	if err := addXuEntry(ctx, tx, e.UserID, e.Kind, e.Amount, e.SourceID, now); err != nil {
		return false, err
	}
	return true, nil
}

func addXuEntry(ctx context.Context, tx pgx.Tx, userID string, kind XuKind, amount int64, ref string, now time.Time) error {
	if _, err := tx.Exec(ctx, `INSERT INTO xu_entries (id, user_id, kind, amount, ref, created_at) VALUES ($1, $2, $3, $4, $5, $6)`,
		NewID(), userID, kind, amount, ref, now); err != nil {
		return fmt.Errorf("insert xu entry: %w", err)
	}
	countXu(ctx, kind, amount)
	return nil
}

func BookXu(ctx context.Context, tx pgx.Tx, secret string, e XuEarning, now time.Time) (bool, error) {
	if _, err := openXuAccount(ctx, tx, secret, e.UserID); err != nil {
		return false, err
	}
	return addXuLot(ctx, tx, e, now)
}

func (r *PostgresXuRepository) CheckIn(ctx context.Context, userID string, amount int64, now time.Time) (XuAccount, int64, error) {
	day := vntime.Day(now)
	var account XuAccount
	var earned int64
	err := postgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		state, err := openXuAccount(ctx, tx, r.tombstoneSecret, userID)
		if err != nil {
			return err
		}
		if state.lastDay.Before(day) {
			streak := int32(1)
			if state.lastDay.Equal(day.AddDate(0, 0, -1)) {
				streak = state.streak + 1
			}
			if _, err := addXuLot(ctx, tx, XuEarning{
				UserID: userID, Kind: XuCheckIn, SourceID: userID + ":" + day.Format(time.DateOnly), Amount: amount, EarnedAt: now,
			}, now); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE xu_accounts SET streak = $2, last_checkin = $3 WHERE user_id = $1`, userID, streak, day); err != nil {
				return fmt.Errorf("record check-in: %w", err)
			}
			earned = amount
		}
		account, err = readXuAccount(ctx, tx, userID, now)
		return err
	})
	if err != nil {
		return XuAccount{}, 0, err
	}
	return account, earned, nil
}

type xuQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func readXuAccount(ctx context.Context, q xuQuerier, userID string, now time.Time) (XuAccount, error) {
	var a XuAccount
	var last, next *time.Time
	err := q.QueryRow(ctx, `WITH live AS (
			SELECT expires_at, sum(remaining)::bigint AS xu FROM xu_lots
			WHERE user_id = $1 AND remaining > 0 AND expires_at > $2 GROUP BY expires_at
		), upcoming AS (SELECT expires_at, xu FROM live ORDER BY expires_at LIMIT 1)
		SELECT a.streak, a.last_checkin, COALESCE((SELECT sum(xu) FROM live), 0)::bigint,
			(SELECT expires_at FROM upcoming), COALESCE((SELECT xu FROM upcoming), 0)
		FROM xu_accounts a WHERE a.user_id = $1`, userID, now).
		Scan(&a.Streak, &last, &a.Balance, &next, &a.NextExpiryXu)
	if errors.Is(err, pgx.ErrNoRows) {
		return XuAccount{}, nil
	}
	if err != nil {
		return XuAccount{}, fmt.Errorf("read xu account: %w", err)
	}
	if last != nil {
		a.LastCheckIn = *last
	}
	if next != nil {
		a.NextExpiryAt = *next
	}
	return a, nil
}

func (r *PostgresXuRepository) Get(ctx context.Context, userID string, now time.Time) (XuAccount, error) {
	return readXuAccount(ctx, r.pool, userID, now)
}

func (r *PostgresXuRepository) ListEntries(ctx context.Context, userID string, after *XuCursor, limit int) ([]XuEntry, error) {
	var at *time.Time
	var id string
	if after != nil {
		at, id = &after.CreatedAt, after.ID
	}
	rows, err := r.pool.Query(ctx, `SELECT id, kind, amount, created_at,
			CASE kind WHEN $5 THEN ref WHEN $6 THEN regexp_replace(ref, ':[0-9]+$', '') ELSE '' END
		FROM xu_entries
		WHERE user_id = $1 AND ($2::timestamptz IS NULL OR (created_at, id) < ($2, $3))
		ORDER BY created_at DESC, id DESC LIMIT $4`, userID, at, id, limit, XuSpend, XuReturn)
	if err != nil {
		return nil, fmt.Errorf("list xu entries: %w", err)
	}
	entries, err := pgx.CollectRows(rows, pgx.RowToStructByPos[XuEntry])
	if err != nil {
		return nil, fmt.Errorf("read xu entries: %w", err)
	}
	return entries, nil
}

func (r *PostgresXuRepository) Liability(ctx context.Context, now time.Time) (XuLiability, error) {
	var l XuLiability
	if err := r.pool.QueryRow(ctx, `SELECT COALESCE(sum(remaining), 0)::bigint, COALESCE(sum(remaining) FILTER (WHERE expires_at <= $2), 0)::bigint
		FROM xu_lots WHERE remaining > 0 AND expires_at > $1`, now, now.Add(xuReportWindow)).Scan(&l.Open, &l.Expiring); err != nil {
		return XuLiability{}, fmt.Errorf("sum open xu: %w", err)
	}
	rows, err := r.pool.Query(ctx, `SELECT kind, sum(amount)::bigint FROM xu_lots
		WHERE earned_at > $1 AND kind IN ($2, $3) GROUP BY kind ORDER BY kind`, now.Add(-xuReportWindow), XuCheckIn, XuReferral)
	if err != nil {
		return XuLiability{}, fmt.Errorf("sum earned xu: %w", err)
	}
	if l.Earned, err = pgx.CollectRows(rows, pgx.RowToStructByPos[XuEarned]); err != nil {
		return XuLiability{}, fmt.Errorf("read earned xu: %w", err)
	}
	if err := r.pool.QueryRow(ctx, `SELECT
			(SELECT COALESCE(sum(amount - returned), 0)::bigint FROM xu_holds WHERE state = $5),
			COALESCE(-sum(amount) FILTER (WHERE kind = $2), 0)::bigint,
			COALESCE(sum(amount) FILTER (WHERE kind = $3), 0)::bigint,
			COALESCE(-sum(amount) FILTER (WHERE kind = $4), 0)::bigint
		FROM xu_entries WHERE created_at > $1 AND kind IN ($2, $3, $4)`,
		now.Add(-xuReportWindow), XuSpend, XuReturn, XuExpire, xuHeld).Scan(&l.Held, &l.Spent, &l.Returned, &l.Expired); err != nil {
		return XuLiability{}, fmt.Errorf("sum moved xu: %w", err)
	}
	return l, nil
}

func (r *PostgresXuRepository) Expire(ctx context.Context, now time.Time) (int, error) {
	total := 0
	for {
		rows, err := r.pool.Query(ctx, `SELECT DISTINCT user_id FROM xu_lots WHERE remaining > 0 AND expires_at <= $1 LIMIT $2`, now, xuSweepBatch)
		if err != nil {
			return total, fmt.Errorf("select expired xu: %w", err)
		}
		users, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return total, fmt.Errorf("read expired xu: %w", err)
		}
		for _, user := range users {
			n, err := r.expireUser(ctx, user, now)
			total += n
			if err != nil {
				return total, err
			}
		}
		if len(users) < xuSweepBatch {
			return total, nil
		}
	}
}

func (r *PostgresXuRepository) expireUser(ctx context.Context, userID string, now time.Time) (int, error) {
	expired := 0
	err := postgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM xu_accounts WHERE user_id = $1 FOR UPDATE`, userID); err != nil {
			return fmt.Errorf("lock xu account: %w", err)
		}
		rows, err := tx.Query(ctx, `SELECT id, remaining FROM xu_lots
			WHERE user_id = $1 AND remaining > 0 AND expires_at <= $2 ORDER BY expires_at, id FOR UPDATE`, userID, now)
		if err != nil {
			return fmt.Errorf("lock expired xu lots: %w", err)
		}
		type lost struct {
			ID     string
			Amount int64
		}
		lots, err := pgx.CollectRows(rows, pgx.RowToStructByPos[lost])
		if err != nil {
			return fmt.Errorf("read expired xu lots: %w", err)
		}
		for _, lot := range lots {
			if _, err := tx.Exec(ctx, `UPDATE xu_lots SET remaining = 0 WHERE id = $1`, lot.ID); err != nil {
				return fmt.Errorf("expire xu lot: %w", err)
			}
			if err := addXuEntry(ctx, tx, userID, XuExpire, -lot.Amount, lot.ID, now); err != nil {
				return err
			}
		}
		expired = len(lots)
		return nil
	})
	if err != nil {
		return 0, err
	}
	return expired, nil
}
