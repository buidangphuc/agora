"use client";

import { useActionState } from "react";

import { buyerAppUrl } from "@/lib/apps";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Card, CardContent } from "@fe-platform/ui/adapters/Card";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Link } from "@fe-platform/ui/adapters/Link";

import {
  type CredentialState,
  validateLogin,
} from "@fe-platform/session/credentials";
import { useCredentialForm } from "@fe-platform/session/use-credential-form";
import { AuthSubmitButton } from "@fe-platform/ui/adapters/AuthSubmitButton";
import { loginAction } from "./actions";

const initial: CredentialState = { ok: false };

export function LoginForm({ returnUrl }: { returnUrl?: string }) {
  const [state, action] = useActionState(loginAction, initial);
  const form = useCredentialForm(state, validateLogin);

  return (
    <div className="mx-auto w-full max-w-sm">
      <Card>
        <CardContent>
          <div className="space-y-5">
            <div className="space-y-1 text-center">
              <h2 className="text-xl font-bold text-text-primary">
                Chào mừng trở lại
              </h2>
              <p className="text-sm text-text-secondary">
                Đăng nhập để quản lý gian hàng của bạn.
              </p>
            </div>

            <form
              action={action}
              onSubmit={form.onSubmit}
              noValidate
              className="space-y-4"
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
                <Link href={buyerAppUrl("/forgot-password")}>
                  Quên mật khẩu?
                </Link>
              </p>

              {state.error && !form.hasFieldErrors && (
                <Alert type="error" description={state.error} />
              )}

              <AuthSubmitButton>Đăng nhập</AuthSubmitButton>

              <p className="text-center text-sm text-text-secondary">
                Chưa có tài khoản?{" "}
                <span className="font-medium">
                  <Link href={buyerAppUrl("/register")}>Đăng ký ngay</Link>
                </span>
              </p>
            </form>
          </div>
        </CardContent>
      </Card>
    </div>
  );
}
