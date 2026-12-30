import type { Metadata } from "next";

import { PlansView } from "@/features/admin/PlansView";
import { OrderForbidden } from "@/features/orders/OrderRefusal";
import { listPlans } from "@/lib/gateway/campaigns";
import { requirePermission } from "@/lib/gateway/permission";
import { getToken } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

export const metadata: Metadata = {
  title: "Gói đăng ký người bán",
  description: "Xem danh mục gói đăng ký của người bán.",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

export default async function PlansPage() {
  const { principal, allowed } = requirePermission("plan.view");
  const token = getToken();
  if (!principal || !token) {
    redirectGuestToLogin("/admin/plans");
    return null;
  }
  if (!allowed) return <OrderForbidden />;
  const res = await listPlans();
  if (res.status === "unauthenticated") {
    redirectGuestToLogin("/admin/plans");
    return null;
  }
  if (res.status === "ok") return <PlansView plans={res.plans} />;
  return <PlansView plans={[]} error="unavailable" />;
}
