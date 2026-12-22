"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { type FormEvent, useState } from "react";

import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Input } from "@fe-platform/ui/adapters/Input";

import { createLabelerAction } from "./labelerActions";

interface Created {
  username: string;
  oneTimePassword: string;
}

export function CreateLabelerForm() {
  const [username, setUsername] = useState("");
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
    const ran = await run(() => createLabelerAction({ username }));
    if (!ran.ok) return;
    const res = ran.value;
    if (res.ok) {
      setCreated(res.data);
      setUsername("");
      return;
    }
    if (res.fieldErrors?.username) setFieldError(res.fieldErrors.username);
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
          label="Tên đăng nhập"
          value={username}
          onChange={(e) => setUsername(e.target.value)}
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
          title={`Đã tạo tài khoản ${created.username}`}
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
