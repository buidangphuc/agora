import type { Metadata } from "next";

import { CreateBatchForm } from "@/features/eval/CreateBatchForm";
import { isAdmin } from "@/lib/gateway/scopes";
import { getPrincipal } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { LinkButton } from "@fe-platform/ui/adapters/LinkButton";
import { Result } from "@fe-platform/ui/adapters/Result";

export const metadata: Metadata = {
  title: "Lô gán nhãn",
  description: "Tạo lô gán nhãn cho bộ chấm.",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

export default async function BatchesPage() {
  const principal = getPrincipal();
  if (!principal) {
    redirectGuestToLogin("/admin/eval/batches");
    return null;
  }
  if (!isAdmin(principal)) {
    return (
      <Result
        status="403"
        title="Cần tài khoản Quản trị"
        subTitle="Chỉ quản trị viên được tạo lô gán nhãn."
        extra={<LinkButton href="/">Quay lại trang chủ</LinkButton>}
      />
    );
  }
  return (
    <section className="flex flex-col gap-4">
      <h1 className="text-2xl font-semibold">Tạo lô gán nhãn</h1>
      <CreateBatchForm />
    </section>
  );
}
