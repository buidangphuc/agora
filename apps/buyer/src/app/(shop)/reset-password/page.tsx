import { AuthPanel } from "@/features/auth/AuthPanel";
import { ResetPasswordForm } from "./ResetPasswordForm";

export const metadata = {
  title: "Đặt lại mật khẩu",
};

export default function ResetPasswordPage() {
  return (
    <AuthPanel
      title="Đặt lại mật khẩu"
      description="Khi đổi mật khẩu, tài khoản của bạn sẽ bị đăng xuất khỏi mọi thiết bị."
    >
      <ResetPasswordForm />
    </AuthPanel>
  );
}
