import { trailOf } from "@/domain/cursorTrail";
import type { Metadata } from "next";

import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import { KycQueueView } from "@/features/admin/KycQueueView";
import { parseKycParams } from "@/features/admin/domain/kycParams";
import {
  OrderForbidden,
  OrderUnavailable,
} from "@/features/orders/OrderRefusal";
import { listKycSubmissions } from "@/lib/gateway/kyc";
import { requirePermission } from "@/lib/gateway/permission";
import { getToken } from "@/lib/gateway/session";

export const metadata: Metadata = {
  title: "Hồ sơ xác minh",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

export default async function KycPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const sp = await searchParams;
  const { principal, allowed } = requirePermission("kyc.view");
  if (!principal || !getToken()) {
    redirectGuestToLogin("/admin/kyc", sp);
    return null;
  }
  if (!allowed) return <OrderForbidden />;

  const { status, cursor } = parseKycParams(sp);
  const result = await listKycSubmissions(status, cursor);
  if (result.status === "unauthenticated") {
    redirectGuestToLogin("/admin/kyc", sp);
    return null;
  }
  if (result.status === "forbidden") return <OrderForbidden />;
  if (result.status !== "ok") {
    return (
      <OrderUnavailable
        title="Hồ sơ xác minh"
        description="Không tải được danh sách hồ sơ xác minh. Vui lòng thử lại sau."
      />
    );
  }
  return (
    <KycQueueView
      cursor={cursor}
      trail={trailOf(sp)}
      items={result.items}
      nextCursor={result.nextCursor}
      status={status}
      canOpen={principal.scopes.includes("kyc.open_document")}
      canDecide={principal.scopes.includes("kyc.decide")}
    />
  );
}
