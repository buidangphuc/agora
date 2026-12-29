import type { Metadata } from "next";

import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import { XuLiabilityCard } from "@/features/finance/XuLiabilityCard";
import { OrderForbidden } from "@/features/orders/OrderRefusal";
import { requirePermission } from "@/lib/gateway/permission";
import { getToken } from "@/lib/gateway/session";
import { getXuLiability } from "@/lib/gateway/xu";

export const metadata: Metadata = {
  title: "Xu của người mua",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

export default async function XuPage() {
  const { principal, allowed } = requirePermission("xu.view");
  if (!principal || !getToken()) {
    redirectGuestToLogin("/admin/xu", {});
    return null;
  }
  if (!allowed) return <OrderForbidden />;
  const xu = await getXuLiability();
  return (
    <div className="mx-auto max-w-6xl p-6">
      <XuLiabilityCard xu={xu} />
    </div>
  );
}
