package events

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"

	logisticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/logistics/v1"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
)

const evParcelMoved = "platform.logistics.v1.ParcelMoved"

func NewParcelHandler(pool TxBeginner, logger *slog.Logger) consume.Handler {
	logger = orDefault(logger)
	return func(ctx context.Context, r consume.Record) error {
		env, err := decode(r.Value)
		if err != nil {
			return err
		}
		if env.GetType() != evParcelMoved {
			return nil
		}
		return apply(ctx, pool, parcelConsumerName, env.GetEventId(), func(tx pgx.Tx) error {
			var e logisticsv1.ParcelMoved
			if err := unmarshal(env.GetPayload(), &e); err != nil {
				return err
			}
			notices, err := parcelNotices(&e)
			if err != nil {
				return err
			}
			notices = slices.DeleteFunc(notices, func(n *notificationv1.Notification) bool {
				if isUserHash(n.GetUserId()) {
					logger.InfoContext(ctx, "notification skipped: reader erased", "code", n.GetCode().String(), "event", env.GetType())
				}
				return isUserHash(n.GetUserId())
			})
			notices, err = forPeopleNotErased(ctx, tx, logger, env.GetType(), notices)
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

func isUserHash(id string) bool {
	raw, err := hex.DecodeString(id)
	return err == nil && len(raw) == sha256.Size
}

type parcelNotice struct {
	code   notificationv1.NotificationCode
	seller bool
}

var parcelTable = map[logisticsv1.ParcelState][]parcelNotice{
	logisticsv1.ParcelState_PARCEL_STATE_OUT_FOR_DELIVERY: {{code: notificationv1.NotificationCode_NOTIFICATION_CODE_PARCEL_OUT_FOR_DELIVERY_BUYER}},
	logisticsv1.ParcelState_PARCEL_STATE_DELIVERED:        {{code: notificationv1.NotificationCode_NOTIFICATION_CODE_PARCEL_DELIVERED_BUYER}},
	logisticsv1.ParcelState_PARCEL_STATE_DELIVERY_FAILED:  {{code: notificationv1.NotificationCode_NOTIFICATION_CODE_PARCEL_DELIVERY_FAILED_BUYER}},
	logisticsv1.ParcelState_PARCEL_STATE_RETURNING: {
		{code: notificationv1.NotificationCode_NOTIFICATION_CODE_PARCEL_RETURNING_BUYER},
		{code: notificationv1.NotificationCode_NOTIFICATION_CODE_PARCEL_RETURNING_SELLER, seller: true},
	},
}

func parcelNotices(e *logisticsv1.ParcelMoved) ([]*notificationv1.Notification, error) {
	if e.GetDirection() != logisticsv1.ParcelDirection_PARCEL_DIRECTION_TO_BUYER {
		return nil, nil
	}
	rows := parcelTable[e.GetState()]
	var notices []*notificationv1.Notification
	for _, row := range rows {
		user, link := e.GetBuyerId(), "/account/orders/"+e.GetOrderId()
		if row.seller {
			user, link = e.GetSellerId(), "/seller/orders/"+e.GetOrderId()
		}
		if e.GetOrderId() == "" || e.GetCode() == "" || user == "" {
			return nil, consume.Permanent(errMissing("ParcelMoved order_id, code, buyer_id or seller_id"))
		}
		params := &notificationv1.NotificationParams{OrderId: &e.OrderId, TrackingCode: &e.Code}
		if row.code == notificationv1.NotificationCode_NOTIFICATION_CODE_PARCEL_DELIVERY_FAILED_BUYER {
			params.ParcelReason = &e.Reason
		}
		notices = append(notices, codedOrderNotice(user, row.code, params, link))
	}
	return notices, nil
}
