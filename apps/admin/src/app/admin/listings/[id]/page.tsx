import { labelOf } from "@/domain/labels";
import { ListingPictures } from "@/features/admin/ListingPictures";
import { ModerationRowControls } from "@/features/admin/ModerationRowControls";
import { OrderForbidden } from "@/features/orders/OrderRefusal";
import { ReadFailure } from "@/features/undos/ReadFailure";
import { getListingForStaff } from "@/lib/gateway/moderation";
import { requirePermission } from "@/lib/gateway/permission";
import { getToken } from "@/lib/gateway/session";
import { ListingStatus } from "@fe-platform/contract/platform/listing/v1/listing_pb";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { formatMoney } from "@fe-platform/ui";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Link } from "@fe-platform/ui/adapters/Link";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import { Result } from "@fe-platform/ui/adapters/Result";
import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Tin đăng",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

export default async function ListingPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  const path = `/admin/listings/${encodeURIComponent(id)}`;
  const { principal, allowed } = requirePermission("moderation.view");
  if (!principal || !getToken()) {
    redirectGuestToLogin(path, {});
    return null;
  }
  if (!allowed) return <OrderForbidden />;

  const result = await getListingForStaff(id);
  if (result.status === "unauthenticated") {
    redirectGuestToLogin(path, {});
    return null;
  }
  if (result.status === "forbidden") return <OrderForbidden />;
  if (result.status === "not_found") {
    return <Result status="404" title="Không tìm thấy tin đăng" />;
  }
  if (result.status !== "ok") {
    return (
      <div className="mx-auto max-w-4xl space-y-4 p-6">
        <PageHeader app="work" title="Tin đăng" />
        <ReadFailure text="Không tải được tin đăng. Vui lòng thử lại sau." />
      </div>
    );
  }
  const { listing } = result;
  return (
    <div className="mx-auto max-w-4xl space-y-4 p-6">
      <PageHeader app="work" title={listing.title} />
      <Link href="/admin/listings">Về hàng chờ kiểm duyệt</Link>
      <Card padded>
        <div className="space-y-3">
          <p className="text-sm">
            {`${labelOf("listingStatus", ListingStatus[listing.state])} · ${formatMoney(listing.price)} · Người bán ${listing.sellerId}`}
          </p>
          <ListingPictures
            title={listing.title}
            urls={listing.imageUrls ?? []}
            large
          />
          <p className="whitespace-pre-wrap break-words">
            {listing.description}
          </p>
          {listing.state === ListingStatus.PENDING_REVIEW &&
          principal.scopes.includes("moderation.decide") ? (
            <ModerationRowControls item={listing} />
          ) : null}
        </div>
      </Card>
    </div>
  );
}
