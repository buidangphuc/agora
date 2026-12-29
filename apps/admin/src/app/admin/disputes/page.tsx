import type { Metadata } from "next";

import {
  DisputeCasesPanel,
  type DisputeFilter,
} from "@/features/admin/DisputeCasesPanel";
import { OrderForbidden } from "@/features/orders/OrderRefusal";
import { getDispute, listDisputes } from "@/lib/gateway/disputes";
import { requirePermission } from "@/lib/gateway/permission";
import { getToken } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

export const metadata: Metadata = {
  title: "Khiếu nại",
  description: "Khiếu nại đang chờ xử lý.",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

const PATH = "/admin/disputes";
const MAX_CURSOR = 256;

const FILTERS: DisputeFilter[] = [
  "open",
  "investigating",
  "resolved",
  "rejected",
];

function first(v: string | string[] | undefined): string {
  const s = Array.isArray(v) ? v[0] : v;
  return typeof s === "string" ? s.trim() : "";
}

export default async function DisputesPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const sp = await searchParams;
  const { principal, allowed } = requirePermission("dispute.view");
  if (!principal || !getToken()) {
    redirectGuestToLogin(PATH, sp);
    return null;
  }
  if (!allowed) return <OrderForbidden />;

  const rawStatus = first(sp.status).toLowerCase() as DisputeFilter;
  const filter = FILTERS.includes(rawStatus) ? rawStatus : "open";
  const disputeId = first(sp.dispute);
  const list = await listDisputes(
    filter.toUpperCase(),
    first(sp.cursor).slice(0, MAX_CURSOR),
  );
  if (list.status === "unauthenticated") {
    redirectGuestToLogin(PATH, sp);
    return null;
  }
  if (list.status === "forbidden") return <OrderForbidden />;
  if (list.status !== "ok") {
    return (
      <div className="mx-auto max-w-6xl p-6">
        <p role="alert" className="text-sm text-text-secondary">
          Không tải được danh sách khiếu nại. Vui lòng thử lại sau.
        </p>
      </div>
    );
  }
  let detail: Awaited<ReturnType<typeof getDispute>> | undefined;
  if (disputeId) {
    detail = await getDispute(disputeId);
    if (detail.status === "unauthenticated") {
      redirectGuestToLogin(PATH, sp);
      return null;
    }
    if (detail.status === "forbidden") return <OrderForbidden />;
  }
  return (
    <>
      {detail && detail.status === "not_found" ? (
        <p role="alert" className="mx-auto max-w-6xl p-6 pb-0 text-sm">
          Không tìm thấy khiếu nại này.
        </p>
      ) : null}
      {detail && detail.status === "unavailable" ? (
        <p role="alert" className="mx-auto max-w-6xl p-6 pb-0 text-sm">
          Không tải được khiếu nại này. Vui lòng thử lại sau.
        </p>
      ) : null}
      <DisputeCasesPanel
        disputes={list.disputes}
        nextCursor={list.nextCursor}
        status={filter}
        detail={detail && detail.status === "ok" ? detail.dispute : undefined}
        canDecide={principal.scopes.includes("dispute.decide")}
      />
    </>
  );
}
