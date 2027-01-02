import type { Metadata } from "next";

import { CreateLabelerForm } from "@/features/eval/CreateLabelerForm";
import { OrderForbidden } from "@/features/orders/OrderRefusal";
import { requirePermission } from "@/lib/gateway/permission";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";

export const metadata: Metadata = {
  title: "Tài khoản gán nhãn",
  description: "Tạo tài khoản cho người gán nhãn.",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

export default async function LabelersPage() {
  const { principal, allowed } = requirePermission("staff.manage");
  if (!principal) {
    redirectGuestToLogin("/admin/eval/labelers");
    return null;
  }
  if (!allowed) return <OrderForbidden />;
  return (
    <section className="flex flex-col gap-4">
      <PageHeader app="work" title="Tài khoản gán nhãn" />
      <CreateLabelerForm />
    </section>
  );
}
