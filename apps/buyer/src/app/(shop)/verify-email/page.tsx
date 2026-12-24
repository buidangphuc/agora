import { AuthPanel } from "@/features/auth/AuthPanel";
import { VerifyEmail } from "./VerifyEmail";

export const metadata = {
  title: "Xác nhận địa chỉ email",
};

export default function VerifyEmailPage() {
  return (
    <AuthPanel
      title="Xác nhận địa chỉ email"
      description="Hoàn tất bước cuối để dùng email này cho tài khoản của bạn."
    >
      <VerifyEmail />
    </AuthPanel>
  );
}
