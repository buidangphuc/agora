"use client";

import { useActionState } from "react";

import {
  type CredentialState,
  validateLogin,
} from "@fe-platform/session/credentials";
import { registerPath } from "@fe-platform/session/return-url";
import { useCredentialForm } from "@fe-platform/session/use-credential-form";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { AuthSubmitButton } from "@fe-platform/ui/adapters/AuthSubmitButton";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Link } from "@fe-platform/ui/adapters/Link";
import { AuthSwitch } from "./AuthPanel";
import { loginAction } from "./actions";

const initial: CredentialState = { ok: false };

export function LoginForm({ returnUrl }: { returnUrl?: string }) {
  const [state, action] = useActionState(loginAction, initial);
  const form = useCredentialForm(state, validateLogin);

  return (
    <div className="flex flex-col gap-6">
      <form
        action={action}
        onSubmit={form.onSubmit}
        noValidate
        className="flex flex-col gap-5"
      >
        {returnUrl ? (
          <input type="hidden" name="returnUrl" value={returnUrl} />
        ) : null}
        <Input
          label="Số điện thoại hoặc email"
          error={form.errors.identifier}
          ref={form.identifierRef}
          id="identifier"
          name="identifier"
          required
          autoComplete="username"
          placeholder="0912 345 678 hoặc ten@example.com"
          onChange={() => form.onChange("identifier")}
          onBlur={() => form.onBlur("identifier")}
        />

        <Input
          label="Mật khẩu"
          error={form.errors.password}
          ref={form.passwordRef}
          id="password"
          name="password"
          type="password"
          required
          autoComplete="current-password"
          placeholder="••••••••"
          onChange={() => form.onChange("password")}
          onBlur={() => form.onBlur("password")}
        />

        <p className="text-right text-sm">
          <Link href="/forgot-password">Quên mật khẩu?</Link>
        </p>

        {state.error && !form.hasFieldErrors && (
          <Alert type="error" description={state.error} />
        )}

        <AuthSubmitButton>Đăng nhập</AuthSubmitButton>
      </form>
      <AuthSwitch prompt="Chưa có tài khoản?">
        <Link
          href={registerPath(returnUrl)}
          variant="secondary"
          size="lg"
          fullWidth
        >
          Đăng ký ngay
        </Link>
      </AuthSwitch>
    </div>
  );
}
