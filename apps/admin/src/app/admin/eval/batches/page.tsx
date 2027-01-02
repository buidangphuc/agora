import type { Metadata } from "next";

import { CreateBatchForm } from "@/features/eval/CreateBatchForm";
import { OrderForbidden } from "@/features/orders/OrderRefusal";
import { requirePermission } from "@/lib/gateway/permission";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";

export const metadata: Metadata = {
  title: "Lô gán nhãn",
  description: "Tạo lô gán nhãn cho bộ chấm.",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

export default async function BatchesPage() {
  const { principal, allowed } = requirePermission("eval.admin");
  if (!principal) {
    redirectGuestToLogin("/admin/eval/batches");
    return null;
  }
  if (!allowed) return <OrderForbidden />;
  return (
    <section className="flex flex-col gap-4">
      <PageHeader app="work" title="Tạo lô gán nhãn" />
      <CreateBatchForm />
    </section>
  );
}
