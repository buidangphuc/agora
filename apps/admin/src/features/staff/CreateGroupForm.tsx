"use client";

import {
  STAFF_PERMISSIONS,
  type StaffPermission,
} from "@/domain/staffPermissions";
import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Input } from "@fe-platform/ui/adapters/Input";
import { type FormEvent, useState } from "react";

import { PermissionFields } from "./PermissionFields";
import { createGroupAction } from "./actions";

export function CreateGroupForm({
  permissions = STAFF_PERMISSIONS,
}: {
  permissions?: readonly StaffPermission[];
}) {
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [selected, setSelected] = useState<string[]>([]);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  async function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setError("");
    setFieldErrors({});
    const ran = await run(() =>
      createGroupAction({ name, description, permissions: selected }),
    );
    if (!ran.ok) return;
    const res = ran.value;
    if (res.ok) {
      setName("");
      setDescription("");
      setSelected([]);
      return;
    }
    if (res.fieldErrors) setFieldErrors(res.fieldErrors);
    else setError(res.error);
  }

  return (
    <form onSubmit={onSubmit} className="flex flex-col gap-4" noValidate>
      <Input
        label="Tên nhóm"
        value={name}
        onChange={(e) => setName(e.target.value)}
        error={fieldErrors.name}
        autoComplete="off"
      />
      <Input
        label="Mô tả"
        value={description}
        onChange={(e) => setDescription(e.target.value)}
        error={fieldErrors.description}
        autoComplete="off"
      />
      <PermissionFields
        permissions={permissions}
        selected={selected}
        onChange={setSelected}
      />
      {fieldErrors.permissions ? (
        <Alert type="error" description={fieldErrors.permissions} />
      ) : null}
      {error ? <Alert type="error" description={error} /> : null}
      <Button type="submit" isLoading={pending}>
        Tạo nhóm
      </Button>
    </form>
  );
}
