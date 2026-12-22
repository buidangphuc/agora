package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// ── Loyalty / daily check-in (F4) ──

func (r *PostgresRepository) CheckIn(ctx context.Context, userID string, day time.Time) (Loyalty, int64, error) {
	d := time.Date(day.UTC().Year(), day.UTC().Month(), day.UTC().Day(), 0, 0, 0, 0, time.UTC)

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Loyalty{}, 0, fmt.Errorf("check-in begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Claim today's check-in; ON CONFLICT DO NOTHING makes it idempotent per day.
	tag, err := tx.Exec(ctx,
		`INSERT INTO checkins (user_id, day) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
		userID, d)
	if err != nil {
		return Loyalty{}, 0, fmt.Errorf("record check-in: %w", err)
	}

	// Load the current account (absent = zero-value snapshot).
	cur, err := loadLoyaltyTx(ctx, tx, userID)
	if err != nil {
		return Loyalty{}, 0, err
	}

	// Already checked in today: no reward, return current snapshot.
	if tag.RowsAffected() == 0 {
		if err := tx.Commit(ctx); err != nil {
			return Loyalty{}, 0, fmt.Errorf("check-in commit: %w", err)
		}
		return cur, 0, nil
	}

	newStreak := int32(1)
	if !cur.LastCheckin.IsZero() && cur.LastCheckin.Equal(d.AddDate(0, 0, -1)) {
		newStreak = cur.Streak + 1
	}
	next := Loyalty{
		Streak:      newStreak,
		CoinBalance: cur.CoinBalance + CheckInCoins,
		LastCheckin: d,
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO loyalty_accounts (user_id, coin_balance, streak, last_checkin)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (user_id) DO UPDATE
		   SET coin_balance = $2, streak = $3, last_checkin = $4`,
		userID, next.CoinBalance, next.Streak, d); err != nil {
		return Loyalty{}, 0, fmt.Errorf("upsert loyalty account: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Loyalty{}, 0, fmt.Errorf("check-in commit: %w", err)
	}
	return next, CheckInCoins, nil
}

func (r *PostgresRepository) GetLoyalty(ctx context.Context, userID string) (Loyalty, error) {
	row := r.pool.QueryRow(ctx,
		`SELECT coin_balance, streak, last_checkin FROM loyalty_accounts WHERE user_id = $1`,
		userID)
	return scanLoyalty(row)
}

// loyaltyRow is the subset of pgx.Row / QueryRow both the pool and a tx satisfy.
type loyaltyRow interface {
	Scan(dest ...any) error
}

func loadLoyaltyTx(ctx context.Context, tx pgx.Tx, userID string) (Loyalty, error) {
	row := tx.QueryRow(ctx,
		`SELECT coin_balance, streak, last_checkin FROM loyalty_accounts WHERE user_id = $1`,
		userID)
	return scanLoyalty(row)
}

func scanLoyalty(row loyaltyRow) (Loyalty, error) {
	var (
		l           Loyalty
		lastCheckin *time.Time
	)
	if err := row.Scan(&l.CoinBalance, &l.Streak, &lastCheckin); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Loyalty{}, nil // no account yet
		}
		return Loyalty{}, fmt.Errorf("get loyalty: %w", err)
	}
	if lastCheckin != nil {
		l.LastCheckin = dayOf(*lastCheckin)
	}
	return l, nil
}
