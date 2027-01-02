import type { Metadata } from "next";

import { ReferralRewardsView } from "@/features/admin/ReferralRewardsView";
import { parseRewardStatus } from "@/features/admin/domain/referralRewardParams";
import { OrderForbidden } from "@/features/orders/OrderRefusal";
import { requirePermission } from "@/lib/gateway/permission";
import { listHeldRewards } from "@/lib/gateway/referralRewards";
import { getToken } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";

export const metadata: Metadata = {
  title: "Thưởng giới thiệu",
  description: "Thưởng giới thiệu đang chờ xử lý.",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

const MAX_CURSOR = 256;

function first(v: string | string[] | undefined): string {
  const s = Array.isArray(v) ? v[0] : v;
  return typeof s === "string" ? s.trim() : "";
}

export default async function ReferralsPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const sp = await searchParams;
  const { principal, allowed } = requirePermission("referral.view");
  const token = getToken();
  if (!principal || !token) {
    redirectGuestToLogin("/admin/referrals", sp);
    return null;
  }
  if (!allowed) return <OrderForbidden />;

  const status = parseRewardStatus(sp.status);
  const result = await listHeldRewards(
    status,
    first(sp.cursor).slice(0, MAX_CURSOR),
  );
  if (result.status === "unauthenticated") {
    redirectGuestToLogin("/admin/referrals", sp);
    return null;
  }
  if (result.status === "forbidden") return <OrderForbidden />;
  if (result.status !== "ok") {
    return (
      <div className="mx-auto max-w-6xl space-y-4 p-6">
        <PageHeader app="work" title="Thưởng giới thiệu" />
        <p role="alert" className="text-sm text-text-secondary">
          Không tải được danh sách thưởng giới thiệu. Vui lòng thử lại sau.
        </p>
      </div>
    );
  }
  return (
    <ReferralRewardsView
      rows={result.rows}
      nextCursor={result.nextCursor}
      status={status}
      linkUsers={principal.scopes.includes("user.view")}
      canDecide={principal.scopes.includes("referral.decide")}
    />
  );
}
