import { AuthPanel } from "@/features/auth/AuthPanel";
import { ForgotPasswordForm } from "./ForgotPasswordForm";

export const metadata = {
  title: "Quên mật khẩu",
};

export default function ForgotPasswordPage() {
  return (
    <AuthPanel
      title="Quên mật khẩu"
      description="Nhập tài khoản của bạn để nhận liên kết đặt lại mật khẩu qua email."
    >
      <ForgotPasswordForm />
    </AuthPanel>
  );
}
