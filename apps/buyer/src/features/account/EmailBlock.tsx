"use client";

import { validateEmail } from "@fe-platform/session/credentials";
import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Tag } from "@fe-platform/ui/adapters/Tag";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { type FormEvent, useState } from "react";

import type { ActionResult } from "@/lib/action-result";
import { resendEmailAction, setEmailAction } from "./actions";

const SENT = "Đã gửi link xác nhận đến email của bạn.";

export function EmailBlock({
  email,
  pendingEmail,
}: {
  email: string;
  pendingEmail: string;
}) {
  const [address, setAddress] = useState("");
  const [password, setPassword] = useState("");
  const [fields, setFields] = useState<{ email?: string; password?: string }>(
    {},
  );
  const [error, setError] = useState("");
  const change = useAsyncAction();
  const resend = useAsyncAction();
  const toast = useToast();

  function report(res: ActionResult) {
    if (res.ok) toast.success(SENT);
    else setError(res.error);
  }

  function submit(event: FormEvent) {
    event.preventDefault();
    const found = {
      email: validateEmail(address),
      password: password === "" ? "Vui lòng nhập mật khẩu." : undefined,
    };
    setFields(found);
    if (found.email || found.password) return;
    void change.run(async () => {
      setError("");
      const res = await setEmailAction(address, password);
      setPassword("");
      if (res.ok) setAddress("");
      report(res);
    });
  }

  function sendAgain() {
    void resend.run(async () => {
      setError("");
      report(await resendEmailAction());
    });
  }

  return (
    <div className="flex flex-col gap-4 p-5">
      {!email && !pendingEmail && (
        <p className="text-sm text-text-secondary">
          Bạn chưa có địa chỉ email.
        </p>
      )}
      {email && (
        <p className="flex flex-wrap items-center gap-2 text-sm">
          <span className="break-all font-medium">{email}</span>
          <Tag color="success">Đã xác nhận</Tag>
        </p>
      )}
      {pendingEmail && (
        <div className="flex flex-wrap items-center gap-2 text-sm">
          <span className="break-all font-medium">{pendingEmail}</span>
          <Tag color="warning">Chờ xác nhận</Tag>
          <Button
            variant="outline"
            isLoading={resend.isRunning}
            disabled={change.isRunning}
            onClick={sendAgain}
          >
            Gửi lại link xác nhận
          </Button>
        </div>
      )}
      {error && <Alert type="error" description={error} />}
      <form onSubmit={submit} noValidate className="flex flex-col gap-4">
        <Input
          label="Email mới"
          type="email"
          required
          autoComplete="email"
          value={address}
          error={fields.email}
          onChange={(e) => {
            setAddress(e.target.value);
            setFields((prev) => ({ ...prev, email: undefined }));
          }}
        />
        <Input
          label="Mật khẩu hiện tại"
          type="password"
          required
          autoComplete="current-password"
          value={password}
          error={fields.password}
          onChange={(e) => {
            setPassword(e.target.value);
            setFields((prev) => ({ ...prev, password: undefined }));
          }}
        />
        <div>
          <Button
            type="submit"
            isLoading={change.isRunning}
            disabled={resend.isRunning}
          >
            Lưu email
          </Button>
        </div>
      </form>
    </div>
  );
}
