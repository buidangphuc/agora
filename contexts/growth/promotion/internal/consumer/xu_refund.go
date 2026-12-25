package consumer

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"
)

const typePaymentRefunded = "platform.payment.v1.PaymentRefunded"

func NewPaymentHandler(pool *pgxpool.Pool, cfg Config) consume.Handler {
	xu := store.NewPostgresXuRepository(pool).WithTombstoneSecret(cfg.TombstoneSecret)
	return func(ctx context.Context, rec consume.Record) error {
		env, err := decode(rec)
		if err != nil {
			return err
		}
		if env.GetType() != typePaymentRefunded {
			return nil
		}
		var ev paymentv1.PaymentRefunded
		if err := unpack(env, &ev); err != nil {
			return err
		}
		if ev.GetXuAmount() == 0 {
			return nil
		}
		if ev.GetXuAmount() < 0 {
			return consume.Permanent(errors.New("xu_amount must not be negative"))
		}
		if err := required("order_id", ev.GetOrderId()); err != nil {
			return err
		}
		if err := required("refund_key", ev.GetRefundKey()); err != nil {
			return err
		}
		returned, err := xu.Return(ctx, ev.GetOrderId(), ev.GetRefundKey(), ev.GetXuAmount(), cfg.now())
		if errors.Is(err, store.ErrXuHoldNotFound) {
			return consume.Permanent(err)
		}
		if err != nil {
			return err
		}
		cfg.logger().InfoContext(ctx, "returned the xu of a refund", "order_id", ev.GetOrderId(), "asked", ev.GetXuAmount(), "returned", returned)
		return nil
	}
}
