package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

func holdIfSuspicious(ctx context.Context, tx pgx.Tx, rewardID string, referee *string, facts HoldFacts, limits HoldLimits) (bool, error) {
	if facts.SellerID != "" {
		if err := tx.QueryRow(ctx, `
			SELECT count(*) FILTER (WHERE seller_id = $2), count(*)
			FROM referral_rewards
			WHERE user_id = $1 AND seller_id IS NOT NULL AND (status <> $3 OR resolution = $4)`,
			facts.ReferrerID, facts.SellerID, RewardVoid, ResolutionVoid).Scan(&facts.ShopOrders, &facts.KnownShopOrders); err != nil {
			return false, err
		}
	}
	if referee != nil {
		if err := loadRegistrations(ctx, tx, *referee, &facts); err != nil {
			return false, err
		}
	}
	signals := HoldSignals(facts, limits)
	if len(signals) == 0 {
		return false, nil
	}
	texts := make([]string, len(signals))
	for i, s := range signals {
		texts[i] = enumtext.Of(s)
	}
	_, err := tx.Exec(ctx, `UPDATE referral_rewards SET status = $3, signals = $2 WHERE id = $1 AND status = $4`, rewardID, texts, RewardHeld, RewardPending)
	return true, err
}

func loadRegistrations(ctx context.Context, tx pgx.Tx, referee string, facts *HoldFacts) error {
	err := tx.QueryRow(ctx, `SELECT registered_at FROM referral_accounts WHERE user_id = $1`, referee).Scan(&facts.RegisteredAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `
		SELECT a.registered_at
		FROM referrals r JOIN referral_accounts a ON a.user_id = r.referee_id
		WHERE r.referrer_id = $1 AND a.registered_at BETWEEN $2 AND $3`,
		facts.ReferrerID, facts.RegisteredAt.Add(-SignupBurstWindow), facts.RegisteredAt.Add(SignupBurstWindow))
	if err != nil {
		return err
	}
	facts.Registrations, err = pgx.CollectRows(rows, pgx.RowTo[time.Time])
	return err
}

const heldColumns = `id, user_id, COALESCE(referee_id, ''), COALESCE(order_id, ''), COALESCE(seller_id, ''), COALESCE(order_total, 0),
	amount, status, signals, created_at, resolution, resolved_by, resolved_at, note`

func scanHeld(row pgx.CollectableRow) (HeldReward, error) {
	var h HeldReward
	var signals []string
	err := row.Scan(&h.ID, &h.ReferrerID, &h.RefereeID, &h.OrderID, &h.SellerID, &h.OrderTotal,
		&h.AmountXU, &h.Status, &signals, &h.CreatedAt, &h.Resolution, &h.ResolvedBy, &h.ResolvedAt, &h.Note)
	for _, text := range signals {
		if s, ok := enumtext.Parse[referralv1.ReferralHoldSignal](text); ok {
			h.Signals = append(h.Signals, s)
		}
	}
	return h, err
}

func (r *PostgresReferralRepo) ListHeldRewards(ctx context.Context, status string, limit, offset int) ([]HeldReward, int64, error) {
	var total int64
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM referral_rewards WHERE status = $1 AND cardinality(signals) > 0`, status).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.pool.Query(ctx, `
		SELECT `+heldColumns+`
		FROM referral_rewards WHERE status = $1 AND cardinality(signals) > 0
		ORDER BY created_at DESC, id DESC
		LIMIT $2 OFFSET $3`, status, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	held, err := pgx.CollectRows(rows, scanHeld)
	return held, total, err
}

func (r *PostgresReferralRepo) GetHeldReward(ctx context.Context, id string) (HeldReward, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+heldColumns+` FROM referral_rewards WHERE id = $1`, id)
	if err != nil {
		return HeldReward{}, err
	}
	held, err := pgx.CollectExactlyOneRow(rows, scanHeld)
	if errors.Is(err, pgx.ErrNoRows) {
		return HeldReward{}, ErrRewardNotFound
	}
	return held, err
}

func (r *PostgresReferralRepo) ResolveHeldReward(ctx context.Context, in ResolveInput) error {
	next := RewardVoid
	if in.Resolution == ResolutionRelease {
		next = RewardPending
	}
	return r.inTx(ctx, func(tx pgx.Tx) error {
		if err := lockLiveUser(ctx, tx, r.tombstoneSecret, in.AdminID); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
			UPDATE referral_rewards SET status = $2, resolution = $3, resolved_by = $4, resolved_at = $5, note = $6
			WHERE id = $1 AND status = $7`, in.RewardID, next, in.Resolution, in.AdminID, in.At, in.Note, RewardHeld)
		if err != nil || tag.RowsAffected() == 1 {
			return err
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM referral_rewards WHERE id = $1)`, in.RewardID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrRewardNotFound
		}
		return ErrRewardNotHeld
	})
}
