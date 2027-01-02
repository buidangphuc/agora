"use client";

import { Alert } from "@fe-platform/ui/adapters/Alert";
import { AuthSubmitButton } from "@fe-platform/ui/adapters/AuthSubmitButton";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Link } from "@fe-platform/ui/adapters/Link";
import { useActionState } from "react";

import { type RequestResetState, requestResetAction } from "./actions";
import { ACCOUNT_FIELD } from "./field";

const initial: RequestResetState = { status: "idle", account: "" };

export function ForgotPasswordForm() {
  const [state, action] = useActionState(requestResetAction, initial);

  return (
    <div className="flex flex-col gap-6">
      {state.status === "sent" && (
        <Alert
          type="success"
          description="Nếu tài khoản có email đã xác nhận, chúng tôi đã gửi liên kết đặt lại mật khẩu đến email đó. Liên kết có hiệu lực trong 15 phút. Nếu chưa nhận được thư sau vài phút, hãy yêu cầu lại. Nếu tài khoản chưa có email đã xác nhận, vui lòng liên hệ bộ phận hỗ trợ."
        />
      )}
      <form action={action} noValidate className="flex flex-col gap-5">
        <Input
          label={ACCOUNT_FIELD.label}
          id={ACCOUNT_FIELD.name}
          name={ACCOUNT_FIELD.name}
          required
          autoComplete="username"
          placeholder={ACCOUNT_FIELD.placeholder}
          defaultValue={state.account}
          error={state.status === "missing" ? ACCOUNT_FIELD.missing : undefined}
        />
        {state.status === "failed" && (
          <Alert
            type="error"
            description={
              state.error ??
              "Chưa gửi được yêu cầu. Vui lòng thử lại sau ít phút."
            }
          />
        )}
        <AuthSubmitButton>Gửi liên kết đặt lại</AuthSubmitButton>
      </form>
      <p className="text-center text-sm">
        <Link href="/login">Quay lại đăng nhập</Link>
      </p>
    </div>
  );
}
