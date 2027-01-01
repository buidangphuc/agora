package events

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/store"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
)

func decisionNotice(l *listingv1.Listing) (notificationv1.NotificationCode, *notificationv1.NotificationParams, bool) {
	params := &notificationv1.NotificationParams{ListingId: &l.Id, ListingTitle: &l.Title}
	switch l.GetStatus() {
	case listingv1.ListingStatus_LISTING_STATUS_PUBLISHED:
		return notificationv1.NotificationCode_NOTIFICATION_CODE_LISTING_APPROVED_SELLER, params, true
	case listingv1.ListingStatus_LISTING_STATUS_REJECTED:
		params.ModerationReason = l.GetModeration().GetReason().Enum()
		return notificationv1.NotificationCode_NOTIFICATION_CODE_LISTING_REJECTED_SELLER, params, true
	case listingv1.ListingStatus_LISTING_STATUS_BANNED:
		params.ModerationReason = l.GetModeration().GetReason().Enum()
		return notificationv1.NotificationCode_NOTIFICATION_CODE_LISTING_BANNED_SELLER, params, true
	default:
		return notificationv1.NotificationCode_NOTIFICATION_CODE_UNSPECIFIED, nil, false
	}
}

func isHoldReason(r listingv1.ModerationReason) bool {
	return r == listingv1.ModerationReason_MODERATION_REASON_SELLER_ENFORCEMENT ||
		r == listingv1.ModerationReason_MODERATION_REASON_SHOP_NOT_ACTIVE
}

func notifyDecision(ctx context.Context, tx pgx.Tx, l *listingv1.Listing) error {
	code, params, ok := decisionNotice(l)
	decidedAt := l.GetModeration().GetDecidedAt()
	if !ok || decidedAt == nil || l.GetSellerId() == "" || isHoldReason(l.GetModeration().GetReason()) {
		return nil
	}
	newer, err := store.NewListingDecisions(tx).SeeNewer(ctx, l.GetId(), decidedAt.AsTime())
	if err != nil {
		return err
	}
	if !newer {
		return nil
	}
	n := &notificationv1.Notification{
		UserId:   l.GetSellerId(),
		Audience: notificationv1.NotificationAudience_NOTIFICATION_AUDIENCE_SELLER,
		Code:     code,
		Params:   params,
		Type:     notificationv1.NotificationType_NOTIFICATION_TYPE_SYSTEM,
		LinkUrl:  "/seller/" + l.GetId() + "/edit",
	}
	if _, err := store.NewNotifications(tx).CreateNotification(ctx, n); err != nil {
		return fmt.Errorf("create decision notification: %w", err)
	}
	return nil
}
