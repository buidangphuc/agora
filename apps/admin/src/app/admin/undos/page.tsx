import { trailOf } from "@/domain/cursorTrail";
import type { Metadata } from "next";

import { UndoQueue } from "@fe-platform/contract/platform/order/v1/order_pb";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import { OrderForbidden } from "@/features/orders/OrderRefusal";
import { UndoWorkView } from "@/features/undos/UndoWorkView";
import { UNDOS_PATH, queueOf } from "@/features/undos/domain/queues";
import { getPrincipal, getToken } from "@/lib/gateway/session";
import { listUndoWork } from "@/lib/gateway/undos";

export const metadata: Metadata = {
  title: "Việc cần xử lý",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

const MAX_CURSOR = 512;

const first = (v: string | string[] | undefined) =>
  Array.isArray(v) ? v[0] : v;

export default async function UndosPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const sp = await searchParams;
  const principal = getPrincipal();
  if (!principal || !getToken()) {
    redirectGuestToLogin(UNDOS_PATH, sp);
    return null;
  }
  const has = (scope: string) => principal.scopes.includes(scope);
  if (!has("return.view") && !has("refund.view") && !has("dispute.view")) {
    return <OrderForbidden />;
  }

  const summary = await listUndoWork(UndoQueue.UNSPECIFIED, "");
  if (summary.status === "unauthenticated") {
    redirectGuestToLogin(UNDOS_PATH, sp);
    return null;
  }
  if (summary.status === "forbidden") return <OrderForbidden />;

  const counts = summary.status === "ok" ? summary.counts : [];
  const named = queueOf(first(sp.queue));
  const chosen = counts.find((c) => c.queue === named);
  const queue =
    (chosen ?? counts.find((c) => c.count > 0))?.queue ?? UndoQueue.UNSPECIFIED;
  const cursor = chosen ? (first(sp.cursor)?.slice(0, MAX_CURSOR) ?? "") : "";
  const rows =
    queue === UndoQueue.UNSPECIFIED ? null : await listUndoWork(queue, cursor);
  if (rows?.status === "unauthenticated") {
    redirectGuestToLogin(UNDOS_PATH, sp);
    return null;
  }
  const failed = summary.status !== "ok" || (rows && rows.status !== "ok");

  return (
    <UndoWorkView
      counts={counts}
      queue={queue}
      items={rows?.status === "ok" ? rows.items : []}
      cursor={cursor}
      trail={trailOf(sp)}
      nextCursor={rows?.status === "ok" ? rows.nextCursor : ""}
      canDecide={has("return.decide")}
      canRetry={has("refund.decide")}
      canCloseHold={has("dispute.decide")}
      linkOrder={has("order.view")}
      error={failed ? "unavailable" : undefined}
    />
  );
}
