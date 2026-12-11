"use client";

import { type FormEvent, useState } from "react";

import { Alert } from "@/components/ui/Alert";
import { Button } from "@/components/ui/Button";
import { Card, CardContent } from "@/components/ui/Card";
import { Input } from "@/components/ui/Input";
import { usePending } from "@/lib/usePending";

import { changePasswordAction } from "./changePasswordActions";

export function ChangePasswordForm() {
  const [oldPassword, setOldPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const { pending, run } = usePending();

  async function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setError("");
    setFieldErrors({});
    let res: Awaited<ReturnType<typeof changePasswordAction>> | undefined;
    try {
      res = await run(() =>
        changePasswordAction({ oldPassword, newPassword, confirmPassword }),
      );
    } catch {
      return;
    }
    if (!res || res.ok) return;
    setOldPassword("");
    setNewPassword("");
    setConfirmPassword("");
    if (res.fieldErrors) setFieldErrors(res.fieldErrors);
    setError(res.error);
  }

  return (
    <div className="mx-auto w-full max-w-sm">
      <Card>
        <CardContent>
          <form onSubmit={onSubmit} noValidate className="space-y-4">
            <Input
              label="Mật khẩu hiện tại"
              type="password"
              autoComplete="current-password"
              value={oldPassword}
              onChange={(e) => setOldPassword(e.target.value)}
              error={fieldErrors.oldPassword}
            />
            <Input
              label="Mật khẩu mới"
              type="password"
              autoComplete="new-password"
              value={newPassword}
              onChange={(e) => setNewPassword(e.target.value)}
              error={fieldErrors.newPassword}
            />
            <Input
              label="Xác nhận mật khẩu mới"
              type="password"
              autoComplete="new-password"
              value={confirmPassword}
              onChange={(e) => setConfirmPassword(e.target.value)}
              error={fieldErrors.confirmPassword}
            />
            {error ? <Alert type="error" description={error} /> : null}
            <Button type="submit" size="lg" isLoading={pending} fullWidth>
              Đổi mật khẩu
            </Button>
          </form>
        </CardContent>
      </Card>
    </div>
  );
}
