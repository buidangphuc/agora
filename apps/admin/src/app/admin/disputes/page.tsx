import type { Metadata } from "next";

import { trailOf } from "@/domain/cursorTrail";
import {
  DisputeCasesPanel,
  type DisputeFilter,
} from "@/features/admin/DisputeCasesPanel";
import { OrderForbidden } from "@/features/orders/OrderRefusal";
import { ReadFailure } from "@/features/undos/ReadFailure";
import { getDispute, listDisputes } from "@/lib/gateway/disputes";
import { requirePermission } from "@/lib/gateway/permission";
import { getToken } from "@/lib/gateway/session";
import { listOrderUndos } from "@/lib/gateway/undos";
import { UndoStage } from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { Card } from "@fe-platform/ui/adapters/Card";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import { UndoCard } from "@fe-platform/ui/adapters/UndoCard";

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
  const cursor = first(sp.cursor).slice(0, MAX_CURSOR);
  const list = await listDisputes(filter.toUpperCase(), cursor);
  if (list.status === "unauthenticated") {
    redirectGuestToLogin(PATH, sp);
    return null;
  }
  if (list.status === "forbidden") return <OrderForbidden />;
  if (list.status !== "ok") {
    return (
      <div className="mx-auto max-w-6xl space-y-4 p-6">
        <PageHeader app="work" title="Khiếu nại" />
        <ReadFailure text="Không tải được danh sách khiếu nại. Vui lòng thử lại sau." />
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
  const dispute = detail?.status === "ok" ? detail.dispute : undefined;
  const undos = dispute ? await listOrderUndos(dispute.orderId) : undefined;
  const undo =
    undos?.status === "ok"
      ? undos.undos.find((u) => u.returnId === dispute?.returnId)
      : undefined;
  return (
    <>
      {detail && detail.status === "not_found" ? (
        <p role="alert" className="mx-auto max-w-6xl p-6 pb-0 text-sm">
          Không tìm thấy khiếu nại này.
        </p>
      ) : null}
      {detail && detail.status === "unavailable" ? (
        <div className="mx-auto max-w-6xl p-6 pb-0">
          <ReadFailure text="Không tải được khiếu nại này. Vui lòng thử lại sau." />
        </div>
      ) : null}
      <DisputeCasesPanel
        disputes={list.disputes}
        nextCursor={list.nextCursor}
        cursor={cursor}
        trail={trailOf(sp)}
        status={filter}
        detail={dispute}
        card={
          undo ? (
            <Card>
              <UndoCard
                undo={undo}
                reader="staff"
                method={PaymentMethod.UNSPECIFIED}
              />
            </Card>
          ) : (
            <ReadFailure text="Chưa tải được phần hoàn và trả." />
          )
        }
        settled={undo?.stage === UndoStage.UNDO_DONE}
        now={Date.now()}
        canDecide={principal.scopes.includes("dispute.decide")}
      />
    </>
  );
}
