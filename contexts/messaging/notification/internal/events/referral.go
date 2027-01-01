package events

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"

	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
)

const (
	referralConsumerName = "notification.referral"
	evRewardReleased     = "platform.referral.v1.ReferralRewardReleased"
)

func NewReferralHandler(pool TxBeginner, logger *slog.Logger) consume.Handler {
	logger = orDefault(logger)
	return func(ctx context.Context, r consume.Record) error {
		env, err := decode(r.Value)
		if err != nil {
			return err
		}
		if env.GetType() != evRewardReleased {
			return nil
		}
		return apply(ctx, pool, referralConsumerName, env.GetEventId(), func(tx pgx.Tx) error {
			var ev referralv1.ReferralRewardReleased
			if err := unmarshal(env.GetPayload(), &ev); err != nil {
				return err
			}
			if ev.GetReferrerId() == "" || ev.GetAmountXu() <= 0 {
				return consume.Permanent(errMissing("ReferralRewardReleased referrer_id or amount_xu"))
			}
			return notifyRespectingPrefs(ctx, tx, logger, &notificationv1.Notification{
				UserId:   ev.GetReferrerId(),
				Audience: notificationv1.NotificationAudience_NOTIFICATION_AUDIENCE_BUYER,
				Code:     notificationv1.NotificationCode_NOTIFICATION_CODE_REFERRAL_REWARD_RELEASED_REFERRER,
				Params:   &notificationv1.NotificationParams{Xu: &ev.AmountXu},
				Type:     notificationv1.NotificationType_NOTIFICATION_TYPE_PROMOTION,
				LinkUrl:  "/account/referral",
			})
		})
	}
}
