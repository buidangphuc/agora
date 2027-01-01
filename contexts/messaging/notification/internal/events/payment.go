package events

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/proto"

	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"
)

const (
	evPayoutChanged         = "platform.payment.v1.PayoutChanged"
	evSellerBalanceChanged  = "platform.payment.v1.SellerBalanceChanged"
	evUnmatchedMoneyChanged = "platform.payment.v1.UnmatchedMoneyChanged"
)

func NewPaymentHandler(pool TxBeginner, logger *slog.Logger) consume.Handler {
	logger = orDefault(logger)
	return func(ctx context.Context, r consume.Record) error {
		env, err := decode(r.Value)
		if err != nil {
			return err
		}
		var msg proto.Message
		switch env.GetType() {
		case evPayoutChanged:
			msg = &paymentv1.PayoutChanged{}
		case evSellerBalanceChanged:
			msg = &paymentv1.SellerBalanceChanged{}
		case evUnmatchedMoneyChanged:
			msg = &paymentv1.UnmatchedMoneyChanged{}
		default:
			return nil
		}
		return apply(ctx, pool, paymentConsumerName, env.GetEventId(), func(tx pgx.Tx) error {
			if err := unmarshal(env.GetPayload(), msg); err != nil {
				return err
			}
			l, err := paymentNotice(msg)
			if err != nil {
				return err
			}
			if l == nil {
				logger.InfoContext(ctx, "payment event without a notice; nobody told", "event", env.GetType())
				return nil
			}
			if l.reader == "" {
				logger.WarnContext(ctx, "payment event missing recipient; skipping", "event", env.GetType())
				return nil
			}
			notices, err := forPeopleNotErased(ctx, tx, logger, env.GetType(),
				[]*notificationv1.Notification{codedOrderNotice(l.reader, l.code, l.params, l.link)})
			if err != nil {
				return err
			}
			for _, n := range notices {
				if err := notifyRespectingPrefs(ctx, tx, logger, n); err != nil {
					return err
				}
			}
			return nil
		})
	}
}
