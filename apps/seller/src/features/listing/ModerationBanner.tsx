import { isHeldByShop } from "@/features/seller/domain/listingStatus";
import type { ViewModeration } from "@/lib/gateway/listings";
import { moderationReasonText } from "@fe-platform/contract/views/moderation";
import { Alert } from "@fe-platform/ui/adapters/Alert";

const HELD_TEXT =
  "Tin đăng đang tạm ẩn vì tài khoản của bạn bị hạn chế. Tin sẽ hiển thị lại khi tài khoản được khôi phục.";

const SHOP_HELD_TEXT =
  "Tin đăng đang tạm ẩn vì cửa hàng không hoạt động. Bạn vẫn sửa được tin; tin sẽ hiển thị lại khi cửa hàng hoạt động trở lại.";

function decision(prefix: string, m?: ViewModeration): string {
  const reason = m ? moderationReasonText(m.reason) : "";
  const note = m?.note?.trim() ?? "";
  return [reason ? `${prefix}: ${reason}.` : `${prefix}.`, note]
    .filter(Boolean)
    .join(" ");
}

/** Seller-facing moderation outcome; never renders screen flags. */
export function ModerationBanner({
  status,
  moderation,
}: { status: string; moderation?: ViewModeration }) {
  switch (status) {
    case "rejected":
      return (
        <Alert
          type="error"
          description={decision("Tin đăng bị từ chối", moderation)}
        />
      );
    case "banned":
      return (
        <Alert
          type="error"
          description={decision("Tin đăng bị khóa", moderation)}
        />
      );
    case "held":
      return (
        <Alert
          type="warning"
          description={
            isHeldByShop({ status, moderation }) ? SHOP_HELD_TEXT : HELD_TEXT
          }
        />
      );
    case "pending_review":
      return <Alert type="info" description="Tin đăng đang chờ kiểm duyệt." />;
    default:
      return null;
  }
}
