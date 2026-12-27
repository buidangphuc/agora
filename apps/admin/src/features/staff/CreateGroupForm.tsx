"use client";

import {
  AREA_LABELS,
  STAFF_PERMISSIONS,
  type StaffPermission,
  togglePermission,
} from "@/domain/staffPermissions";
import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Checkbox } from "@fe-platform/ui/adapters/Checkbox";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { type FormEvent, useState } from "react";

import { createGroupAction } from "./actions";

export function CreateGroupForm({
  permissions = STAFF_PERMISSIONS,
}: {
  permissions?: readonly StaffPermission[];
}) {
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [selected, setSelected] = useState<string[]>([]);
  const [confirming, setConfirming] = useState<StaffPermission | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  const grantable = permissions.filter((p) => !p.ownerOnly);
  const areas = [...new Set(grantable.map((p) => p.area))];

  const set = (permission: string, on: boolean) =>
    setSelected((s) => togglePermission(s, permission, on, permissions));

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
    <>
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
        {areas.map((area) => (
          <fieldset key={area} className="flex flex-col gap-2">
            <legend className="text-sm font-medium">
              {AREA_LABELS[area] ?? area}
            </legend>
            {grantable
              .filter((p) => p.area === area)
              .map((p) => (
                <Checkbox
                  key={p.name}
                  label={p.sensitive ? `${p.label} (nhạy cảm)` : p.label}
                  checked={selected.includes(p.name)}
                  onCheckedChange={(on) => {
                    if (on && p.sensitive) setConfirming(p);
                    else set(p.name, on);
                  }}
                />
              ))}
          </fieldset>
        ))}
        {fieldErrors.permissions ? (
          <Alert type="error" description={fieldErrors.permissions} />
        ) : null}
        {error ? <Alert type="error" description={error} /> : null}
        <Button type="submit" isLoading={pending}>
          Tạo nhóm
        </Button>
      </form>
      <Modal
        isOpen={confirming !== null}
        onClose={() => setConfirming(null)}
        title="Cấp quyền nhạy cảm?"
        description={confirming?.label}
        footer={
          <>
            <Button
              type="button"
              variant="secondary"
              onClick={() => setConfirming(null)}
            >
              Huỷ
            </Button>
            <Button
              type="button"
              onClick={() => {
                if (confirming) set(confirming.name, true);
                setConfirming(null);
              }}
            >
              Cấp quyền
            </Button>
          </>
        }
      >
        <p>Người trong nhóm sẽ làm được việc ảnh hưởng tới tiền hoặc hồ sơ.</p>
      </Modal>
    </>
  );
}
