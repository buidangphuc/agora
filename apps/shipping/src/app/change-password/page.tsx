import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import type { Metadata } from "next";

import { ChangePasswordForm } from "@/features/auth/ChangePasswordForm";

export const metadata: Metadata = {
  title: "Đổi mật khẩu",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

export default async function ChangePasswordPage() {
  return (
    <main className="mx-auto w-full max-w-page space-y-6 px-4 py-10">
      <PageHeader
        app="work"
        title="Đổi mật khẩu"
        description="Đặt mật khẩu mới trước khi tiếp tục."
      />
      <ChangePasswordForm />
    </main>
  );
}
