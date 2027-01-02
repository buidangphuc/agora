import { trailOf } from "@/domain/cursorTrail";
import type { Metadata } from "next";

import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import { CodFlagsView } from "@/features/admin/CodFlagsView";
import { parseCodFlagStatus } from "@/features/admin/domain/codFlagParams";
import {
  OrderForbidden,
  OrderUnavailable,
} from "@/features/orders/OrderRefusal";
import { listCodFlags } from "@/lib/gateway/codFlags";
import { requirePermission } from "@/lib/gateway/permission";
import { getToken } from "@/lib/gateway/session";

export const metadata: Metadata = {
  title: "Cờ COD",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

const MAX_CURSOR = 256;

export default async function CodFlagsPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const sp = await searchParams;
  const { principal, allowed } = requirePermission("cod_flag.view");
  if (!principal || !getToken()) {
    redirectGuestToLogin("/admin/cod-flags", sp);
    return null;
  }
  if (!allowed) return <OrderForbidden />;

  const status = parseCodFlagStatus(sp.status);
  const raw = Array.isArray(sp.cursor) ? sp.cursor[0] : sp.cursor;
  const cursor = (raw?.trim() ?? "").slice(0, MAX_CURSOR);
  const result = await listCodFlags(status, cursor);
  if (result.status === "unauthenticated") {
    redirectGuestToLogin("/admin/cod-flags", sp);
    return null;
  }
  if (result.status === "forbidden") return <OrderForbidden />;
  if (result.status !== "ok") {
    return (
      <OrderUnavailable
        title="Cờ COD"
        description="Không tải được danh sách cảnh báo hoàn tiền COD. Vui lòng thử lại sau."
      />
    );
  }
  return (
    <CodFlagsView
      cursor={cursor}
      trail={trailOf(sp)}
      rows={result.rows}
      nextCursor={result.nextCursor}
      status={status}
      canDecide={principal.scopes.includes("cod_flag.decide")}
      linkSeller={principal.scopes.includes("user.view")}
    />
  );
}
