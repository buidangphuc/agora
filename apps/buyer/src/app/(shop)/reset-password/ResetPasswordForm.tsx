"use client";

import {
  MAX_PASSWORD_BYTES,
  MIN_PASSWORD,
} from "@fe-platform/session/credentials";
import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Link } from "@fe-platform/ui/adapters/Link";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { useRouter } from "next/navigation";
import { type FormEvent, useRef, useState } from "react";

import { useFragmentToken } from "@/features/auth/useFragmentToken";
import { type ResetOutcome, resetPasswordAction } from "./actions";

export function ResetPasswordForm() {
  const [outcome, setOutcome] = useState<ResetOutcome | null>(null);
  const [fieldError, setFieldError] = useState<string>();
  const passwordRef = useRef<HTMLInputElement>(null);
  const token = useFragmentToken(setOutcome);
  const { isRunning, run } = useAsyncAction();
  const router = useRouter();
  const toast = useToast();

  if (token === "" || outcome === "invalid") {
    return (
      <div className="flex flex-col gap-4">
        <Alert
          type="error"
          description="Liên kết đặt lại mật khẩu không còn hiệu lực. Hãy yêu cầu liên kết mới."
        />
        <Link href="/forgot-password">Yêu cầu liên kết mới</Link>
      </div>
    );
  }

  function submit(event: FormEvent) {
    event.preventDefault();
    const password = passwordRef.current?.value ?? "";
    if (password.length < MIN_PASSWORD) {
      setFieldError(`Mật khẩu tối thiểu ${MIN_PASSWORD} ký tự.`);
      passwordRef.current?.focus();
      return;
    }
    if (new TextEncoder().encode(password).length > MAX_PASSWORD_BYTES) {
      setFieldError("Mật khẩu quá dài. Hãy chọn mật khẩu ngắn hơn.");
      passwordRef.current?.focus();
      return;
    }
    if (!token) return;
    void run(async () => {
      setOutcome(null);
      const result = await resetPasswordAction(token, password);
      setOutcome(result);
      if (result === "reset") {
        toast.success("Đã đặt mật khẩu mới. Vui lòng đăng nhập lại.");
        router.replace("/login");
      }
    });
  }

  return (
    <form onSubmit={submit} noValidate className="flex flex-col gap-5">
      <Input
        label="Mật khẩu mới"
        id="new-password"
        name="new-password"
        type="password"
        required
        autoComplete="new-password"
        ref={passwordRef}
        error={fieldError}
        onChange={() => setFieldError(undefined)}
      />
      {outcome === "failed" && (
        <Alert
          type="error"
          description="Chưa đặt được mật khẩu mới. Vui lòng thử lại."
        />
      )}
      <Button
        type="submit"
        size="lg"
        fullWidth
        disabled={token === null || outcome === "reset"}
        isLoading={isRunning}
      >
        Đặt mật khẩu mới
      </Button>
    </form>
  );
}
