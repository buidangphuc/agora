import type { Metadata } from "next";

import {
  GATEWAY_DENIED,
  NO_ADMIN_SCOPE,
  VoucherForbidden,
} from "@/features/vouchers/VoucherForbidden";
import { VoucherListView } from "@/features/vouchers/VoucherListView";
import { XuLiabilityCard } from "@/features/vouchers/XuLiabilityCard";
import { requirePermission } from "@/lib/gateway/permission";
import { getToken } from "@/lib/gateway/session";
import { listPlatformVouchers } from "@/lib/gateway/vouchers";
import { getXuLiability } from "@/lib/gateway/xu";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

export const metadata: Metadata = {
  title: "Voucher sàn",
  description: "Danh sách voucher áp dụng cho toàn sàn.",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

type SearchParams = Record<string, string | string[] | undefined>;

const MAX_CURSOR = 512;

function cursorFrom(sp: SearchParams): string {
  const raw = sp.cursor;
  const v = Array.isArray(raw) ? raw[0] : raw;
  return v && v.length <= MAX_CURSOR ? v : "";
}

export default async function VouchersPage({
  searchParams,
}: {
  searchParams: Promise<SearchParams>;
}) {
  const sp = await searchParams;
  const { principal, allowed } = requirePermission("voucher.view");
  const token = getToken();
  if (!principal || !token) {
    redirectGuestToLogin("/admin/vouchers", sp);
    return null;
  }
  if (!allowed) {
    return <VoucherForbidden subTitle={NO_ADMIN_SCOPE} />;
  }

  const canEdit = principal.scopes.includes("voucher.edit");
  const seesXu = principal.scopes.includes("promotion.admin");
  const cursor = cursorFrom(sp);
  const [result, xu] = await Promise.all([
    listPlatformVouchers(cursor),
    seesXu ? getXuLiability() : null,
  ]);
  const now = new Date();
  if (result.status === "unauthenticated") {
    redirectGuestToLogin("/admin/vouchers", sp);
    return null;
  }
  if (result.status === "forbidden") {
    return <VoucherForbidden subTitle={GATEWAY_DENIED} />;
  }
  const list =
    result.status === "ok" ? (
      <VoucherListView
        canEdit={canEdit}
        vouchers={result.vouchers}
        nextCursor={result.nextCursor}
        cursor={cursor}
        now={now}
      />
    ) : (
      <VoucherListView
        canEdit={canEdit}
        vouchers={[]}
        nextCursor=""
        cursor={cursor}
        now={now}
        error="unavailable"
      />
    );
  return (
    <div className="flex flex-col gap-6 md:gap-8">
      {list}
      {seesXu ? <XuLiabilityCard xu={xu} /> : null}
    </div>
  );
}
