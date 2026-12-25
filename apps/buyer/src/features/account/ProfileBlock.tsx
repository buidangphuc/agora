"use client";

import { validateDisplayName } from "@fe-platform/session/credentials";
import { useAsyncAction } from "@fe-platform/ui";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Input } from "@fe-platform/ui/adapters/Input";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { type FormEvent, useState } from "react";

import { updateProfileAction } from "./actions";

const HELP =
  "Người khác thấy tên này trong đánh giá và trò chuyện mới. Để trống nếu bạn không muốn hiện tên.";

export function ProfileBlock({
  phone,
  displayName,
}: {
  phone: string;
  displayName: string;
}) {
  const [name, setName] = useState(displayName);
  const [error, setError] = useState<string>();
  const save = useAsyncAction();
  const toast = useToast();

  function submit(event: FormEvent) {
    event.preventDefault();
    const invalid = validateDisplayName(name);
    setError(invalid);
    if (invalid) return;
    void save.run(async () => {
      const res = await updateProfileAction(name);
      if (res.ok) toast.success("Đã lưu tên hiển thị.");
      else setError(res.error);
    });
  }

  return (
    <div className="flex flex-col gap-4 p-5">
      {phone && (
        <p className="text-sm">
          Số điện thoại đăng nhập:{" "}
          <span className="font-medium">{phone.replace(/^\+84/, "0")}</span>
        </p>
      )}
      <form onSubmit={submit} noValidate className="flex flex-col gap-4">
        <Input
          label="Tên hiển thị"
          autoComplete="nickname"
          value={name}
          error={error}
          helperText={error ? undefined : HELP}
          onChange={(e) => {
            setName(e.target.value);
            setError(undefined);
          }}
        />
        <div>
          <Button type="submit" isLoading={save.isRunning}>
            Lưu tên hiển thị
          </Button>
        </div>
      </form>
    </div>
  );
}
