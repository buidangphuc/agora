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
      <h1 className="text-center text-2xl font-bold text-text-primary">
        Đổi mật khẩu
      </h1>
      <p className="text-center text-sm text-text-secondary">
        Đặt mật khẩu mới trước khi tiếp tục.
      </p>
      <ChangePasswordForm />
    </main>
  );
}
