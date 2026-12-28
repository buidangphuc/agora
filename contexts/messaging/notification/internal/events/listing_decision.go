package events

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/store"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
)

const unknownReasonText = "Khác"

var decisionReasons = map[listingv1.ModerationReason]string{
	listingv1.ModerationReason_MODERATION_REASON_UNSPECIFIED:        unknownReasonText,
	listingv1.ModerationReason_MODERATION_REASON_PROHIBITED_ITEM:    "Hàng cấm",
	listingv1.ModerationReason_MODERATION_REASON_COUNTERFEIT:        "Hàng giả",
	listingv1.ModerationReason_MODERATION_REASON_SCAM:               "Lừa đảo",
	listingv1.ModerationReason_MODERATION_REASON_MISLEADING:         "Thông tin gây hiểu lầm",
	listingv1.ModerationReason_MODERATION_REASON_INAPPROPRIATE:      "Nội dung không phù hợp",
	listingv1.ModerationReason_MODERATION_REASON_DUPLICATE:          "Tin đăng trùng lặp",
	listingv1.ModerationReason_MODERATION_REASON_SELLER_ENFORCEMENT: "Tài khoản người bán bị hạn chế",
	listingv1.ModerationReason_MODERATION_REASON_SHOP_NOT_ACTIVE:    "Cửa hàng không hoạt động",
	listingv1.ModerationReason_MODERATION_REASON_OTHER:              unknownReasonText,
}

func decisionNotice(l *listingv1.Listing) (title, body string, ok bool) {
	reason, known := decisionReasons[l.GetModeration().GetReason()]
	if !known {
		reason = unknownReasonText
	}
	switch l.GetStatus() {
	case listingv1.ListingStatus_LISTING_STATUS_PUBLISHED:
		return "Sản phẩm đã được duyệt", fmt.Sprintf("Sản phẩm %q đã được duyệt và đang bán.", l.GetTitle()), true
	case listingv1.ListingStatus_LISTING_STATUS_REJECTED:
		return "Sản phẩm bị từ chối", fmt.Sprintf("Sản phẩm %q bị từ chối. Lý do: %s. Bạn có thể sửa và gửi lại.", l.GetTitle(), reason), true
	case listingv1.ListingStatus_LISTING_STATUS_BANNED:
		return "Sản phẩm bị khóa", fmt.Sprintf("Sản phẩm %q bị khóa. Lý do: %s.", l.GetTitle(), reason), true
	default:
		return "", "", false
	}
}

func isHoldReason(r listingv1.ModerationReason) bool {
	return r == listingv1.ModerationReason_MODERATION_REASON_SELLER_ENFORCEMENT ||
		r == listingv1.ModerationReason_MODERATION_REASON_SHOP_NOT_ACTIVE
}

func notifyDecision(ctx context.Context, tx pgx.Tx, l *listingv1.Listing) error {
	title, body, ok := decisionNotice(l)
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
		UserId:  l.GetSellerId(),
		Title:   title,
		Body:    body,
		Type:    notificationv1.NotificationType_NOTIFICATION_TYPE_SYSTEM,
		LinkUrl: "/seller/" + l.GetId() + "/edit",
	}
	if _, err := store.NewNotifications(tx).CreateNotification(ctx, n); err != nil {
		return fmt.Errorf("create decision notification: %w", err)
	}
	return nil
}
