package consumer

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
)

func checkReward(ev *referralv1.ReferralRewardReleased) error {
	if err := required("reward_id", ev.GetRewardId()); err != nil {
		return err
	}
	if err := required("referrer_id", ev.GetReferrerId()); err != nil {
		return err
	}
	if ev.GetReleasedAt() == nil {
		return consume.Permanent(errors.New("released_at is required"))
	}
	if ev.GetAmountXu() <= 0 {
		return consume.Permanent(errors.New("amount_xu must be > 0"))
	}
	return nil
}

func bookReward(ctx context.Context, pool *pgxpool.Pool, cfg Config, env *eventsv1.EventEnvelope) error {
	var ev referralv1.ReferralRewardReleased
	if err := unpack(env, &ev); err != nil {
		return err
	}
	if err := checkReward(&ev); err != nil {
		return err
	}
	booked := false
	err := postgres.WithTx(ctx, pool, func(tx pgx.Tx) error {
		var err error
		booked, err = store.BookXu(ctx, tx, cfg.TombstoneSecret, store.XuEarning{
			UserID:   ev.GetReferrerId(),
			Kind:     store.XuReferral,
			SourceID: ev.GetRewardId(),
			Amount:   ev.GetAmountXu(),
			EarnedAt: ev.GetReleasedAt().AsTime(),
		}, cfg.now())
		return err
	})
	if errors.Is(err, store.ErrUserErased) {
		cfg.logSkipped(ctx, env)
		return nil
	}
	if err != nil {
		return err
	}
	cfg.logger().DebugContext(ctx, "referral reward event applied", "key_fp", logx.PrincipalFP(ev.GetReferrerId()), "booked", booked)
	return nil
}
