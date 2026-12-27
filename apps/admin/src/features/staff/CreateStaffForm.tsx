"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Checkbox } from "@fe-platform/ui/adapters/Checkbox";
import { Input } from "@fe-platform/ui/adapters/Input";
import { type FormEvent, useState } from "react";

import { createStaffAction } from "./actions";

export function CreateStaffForm({
  groups,
}: {
  groups: readonly { id: string; name: string }[];
}) {
  const [identifier, setIdentifier] = useState("");
  const [displayName, setDisplayName] = useState("");
  const [groupIds, setGroupIds] = useState<string[]>([]);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const [password, setPassword] = useState("");
  const { isRunning: pending, run } = useAsyncAction();

  async function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setError("");
    setFieldErrors({});
    setPassword("");
    const ran = await run(() =>
      createStaffAction({ identifier, displayName, groupIds }),
    );
    if (!ran.ok) return;
    const res = ran.value;
    if (res.ok) {
      setPassword(res.data.oneTimePassword);
      setIdentifier("");
      setDisplayName("");
      setGroupIds([]);
      return;
    }
    if (res.fieldErrors) setFieldErrors(res.fieldErrors);
    else setError(res.error);
  }

  return (
    <div className="flex flex-col gap-4">
      <form onSubmit={onSubmit} className="flex flex-col gap-4" noValidate>
        <Input
          label="Số điện thoại hoặc email"
          value={identifier}
          onChange={(e) => setIdentifier(e.target.value)}
          error={fieldErrors.identifier}
          autoComplete="off"
        />
        <Input
          label="Tên hiển thị"
          value={displayName}
          onChange={(e) => setDisplayName(e.target.value)}
          error={fieldErrors.displayName}
          autoComplete="off"
        />
        <fieldset className="flex flex-col gap-2">
          <legend className="text-sm font-medium">Nhóm quyền</legend>
          {groups.length === 0 ? <p>Chưa có nhóm quyền.</p> : null}
          {groups.map((g) => (
            <Checkbox
              key={g.id}
              label={g.name}
              checked={groupIds.includes(g.id)}
              onCheckedChange={(on) =>
                setGroupIds((ids) =>
                  on ? [...ids, g.id] : ids.filter((id) => id !== g.id),
                )
              }
            />
          ))}
        </fieldset>
        {error ? <Alert type="error" description={error} /> : null}
        <Button type="submit" isLoading={pending}>
          Thêm nhân viên
        </Button>
      </form>
      {password ? (
        <Alert
          type="success"
          title="Đã thêm nhân viên"
          description={
            <div className="flex flex-col gap-2">
              <span>
                Mật khẩu một lần để giao cho nhân viên, chỉ hiển thị một lần:
              </span>
              <code data-testid="one-time-password">{password}</code>
            </div>
          }
        />
      ) : null}
    </div>
  );
}
