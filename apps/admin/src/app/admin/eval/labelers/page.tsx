import type { Metadata } from "next";

import { CreateLabelerForm } from "@/features/eval/CreateLabelerForm";
import { isAdmin } from "@/lib/gateway/scopes";
import { getPrincipal } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { LinkButton } from "@fe-platform/ui/adapters/LinkButton";
import { Result } from "@fe-platform/ui/adapters/Result";

export const metadata: Metadata = {
  title: "Tài khoản gán nhãn",
  description: "Tạo tài khoản cho người gán nhãn.",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

export default async function LabelersPage() {
  const principal = getPrincipal();
  if (!principal) {
    redirectGuestToLogin("/admin/eval/labelers");
    return null;
  }
  if (!isAdmin(principal)) {
    return (
      <Result
        status="403"
        title="Cần tài khoản Quản trị"
        subTitle="Chỉ quản trị viên được tạo tài khoản gán nhãn."
        extra={<LinkButton href="/">Quay lại trang chủ</LinkButton>}
      />
    );
  }
  return (
    <section className="flex flex-col gap-4">
      <h1 className="text-2xl font-semibold">Tài khoản gán nhãn</h1>
      <CreateLabelerForm />
    </section>
  );
}
