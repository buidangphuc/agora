package consumer

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

const typeUserStatusChanged = "platform.identity.v1.UserStatusChanged"

var accountStatuses = map[identityv1.UserStatus]string{
	identityv1.UserStatus_USER_STATUS_ACTIVE:     store.AccountStatusActive,
	identityv1.UserStatus_USER_STATUS_RESTRICTED: store.AccountStatusRestricted,
	identityv1.UserStatus_USER_STATUS_SUSPENDED:  store.AccountStatusSuspended,
	identityv1.UserStatus_USER_STATUS_BANNED:     store.AccountStatusBanned,
}

func NewAccountStatusHandler(pool *pgxpool.Pool, cfg Config) consume.Handler {
	repo := store.NewPostgresAccountStatusRepository(pool).WithTombstoneSecret(cfg.TombstoneSecret)
	return func(ctx context.Context, rec consume.Record) error {
		env, err := decode(rec)
		if err != nil {
			return err
		}
		if env.GetType() != typeUserStatusChanged {
			return nil
		}
		var ev identityv1.UserStatusChanged
		if err := unpack(env, &ev); err != nil {
			return err
		}
		if err := required("user_id", ev.GetUserId()); err != nil {
			return err
		}
		if ev.GetChangedAt() == nil {
			return consume.Permanent(errors.New("changed_at is required"))
		}
		status, known := accountStatuses[ev.GetStatus()]
		if !known {
			return nil
		}
		a := store.AccountStatus{Status: status, ChangedAt: ev.GetChangedAt().AsTime()}
		if ev.GetUntil() != nil {
			until := ev.GetUntil().AsTime()
			a.Until = &until
		}
		if err := repo.Apply(ctx, ev.GetUserId(), a); err != nil {
			return err
		}
		cfg.logger().DebugContext(ctx, "user status event applied", "key_fp", logx.PrincipalFP(ev.GetUserId()), "status", status)
		return nil
	}
}
