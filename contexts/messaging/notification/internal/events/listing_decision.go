package events

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/store"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
)

const reasonSellerEnforcement = "seller_enforcement"

var decisionReasons = map[string]string{
	"prohibited_item": "Hàng cấm",
	"counterfeit":     "Hàng giả",
	"misleading":      "Thông tin gây hiểu lầm",
	"inappropriate":   "Nội dung không phù hợp",
	"duplicate":       "Tin trùng lặp",
	"other":           "Khác",
}

func decisionNotice(l *listingv1.Listing) (title, body string, ok bool) {
	reason := l.GetModeration().GetReasonCode()
	if text, known := decisionReasons[reason]; known {
		reason = text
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

func notifyDecision(ctx context.Context, tx pgx.Tx, l *listingv1.Listing) error {
	title, body, ok := decisionNotice(l)
	decidedAt := l.GetModeration().GetDecidedAt()
	if !ok || decidedAt == nil || l.GetSellerId() == "" {
		return nil
	}
	newer, err := store.NewListingDecisions(tx).SeeNewer(ctx, l.GetId(), decidedAt.AsTime())
	if err != nil {
		return err
	}
	if !newer || l.GetModeration().GetReasonCode() == reasonSellerEnforcement {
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
