"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { type FormEvent, useState } from "react";

import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Input } from "@fe-platform/ui/adapters/Input";

import { createLabelerAction } from "./labelerActions";

interface Created {
  identifier: string;
  oneTimePassword: string;
}

export function CreateLabelerForm() {
  const [identifier, setIdentifier] = useState("");
  const [fieldError, setFieldError] = useState("");
  const [error, setError] = useState("");
  const [created, setCreated] = useState<Created | null>(null);
  const [copied, setCopied] = useState(false);
  const { isRunning: pending, run } = useAsyncAction();

  async function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setError("");
    setFieldError("");
    setCreated(null);
    setCopied(false);
    const ran = await run(() => createLabelerAction({ identifier }));
    if (!ran.ok) return;
    const res = ran.value;
    if (res.ok) {
      setCreated(res.data);
      setIdentifier("");
      return;
    }
    if (res.fieldErrors?.identifier) setFieldError(res.fieldErrors.identifier);
    else setError(res.error);
  }

  async function onCopy() {
    if (!created) return;
    await navigator.clipboard?.writeText(created.oneTimePassword);
    setCopied(true);
  }

  return (
    <div className="flex flex-col gap-4">
      <form onSubmit={onSubmit} className="flex flex-col gap-4" noValidate>
        <Input
          label="Số điện thoại hoặc email"
          value={identifier}
          onChange={(e) => setIdentifier(e.target.value)}
          error={fieldError}
          autoComplete="off"
        />
        {error ? <Alert type="error" description={error} /> : null}
        <Button type="submit" isLoading={pending}>
          Tạo tài khoản gán nhãn
        </Button>
      </form>
      {created ? (
        <Alert
          type="success"
          title={`Đã tạo tài khoản ${created.identifier}`}
          description={
            <div className="flex flex-col gap-2">
              <span>
                Mật khẩu một lần, chỉ hiển thị một lần và sẽ mất khi rời trang:
              </span>
              <code data-testid="one-time-password">
                {created.oneTimePassword}
              </code>
              <Button type="button" onClick={onCopy}>
                {copied ? "Đã sao chép" : "Sao chép"}
              </Button>
            </div>
          }
        />
      ) : null}
    </div>
  );
}
