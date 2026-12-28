"use client";

import { STAFF_PERMISSIONS } from "@/domain/staffPermissions";
import type { StaffGroupView } from "@/lib/gateway/staff";
import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { useRouter } from "next/navigation";
import { type FormEvent, useState } from "react";

import { ConfirmAction, signInAgain } from "./ConfirmAction";
import { PermissionFields } from "./PermissionFields";
import { archiveGroupAction, updateGroupAction } from "./actions";

export function EditGroupForm({ group }: { group: StaffGroupView }) {
  const router = useRouter();
  const [name, setName] = useState(group.name);
  const [description, setDescription] = useState(group.description);
  const [selected, setSelected] = useState(() =>
    group.permissions.filter((name) =>
      STAFF_PERMISSIONS.some((p) => p.name === name),
    ),
  );
  const [confirming, setConfirming] = useState(false);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);
  const { isRunning: pending, run } = useAsyncAction();
  const removes = group.permissions.some((p) => !selected.includes(p));

  async function save() {
    setError("");
    setFieldErrors({});
    setSaved(false);
    const ran = await run(() =>
      updateGroupAction({
        groupId: group.id,
        name,
        description,
        permissions: selected,
        basePermissions: group.permissions,
        shownMemberCount: group.memberCount,
      }),
    );
    if (!ran.ok) return;
    setConfirming(false);
    const res = ran.value;
    if (res.ok) setSaved(true);
    else if (res.fieldErrors) setFieldErrors(res.fieldErrors);
    else setError(res.error);
  }

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (removes && group.memberCount > 0) setConfirming(true);
    else void save();
  }

  return (
    <div className="flex flex-col items-start gap-4">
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
          permissions={STAFF_PERMISSIONS}
          selected={selected}
          onChange={setSelected}
        />
        {fieldErrors.permissions ? (
          <Alert type="error" description={fieldErrors.permissions} />
        ) : null}
        {error ? <Alert type="error" description={error} /> : null}
        {saved ? <Alert type="success" description="Đã lưu nhóm." /> : null}
        <Button type="submit" isLoading={pending}>
          Lưu thay đổi
        </Button>
      </form>
      <ConfirmAction
        label="Lưu trữ nhóm"
        description={
          group.memberCount > 0
            ? signInAgain(group.memberCount)
            : "Nhóm chưa có ai."
        }
        confirmLabel="Xác nhận lưu trữ"
        danger
        onConfirm={() => archiveGroupAction(group.id)}
        onDone={() => router.push("/admin/staff/groups")}
      />
      <Modal
        isOpen={confirming}
        onClose={() => setConfirming(false)}
        title="Bớt quyền của nhóm?"
        description={signInAgain(group.memberCount)}
        footer={
          <>
            <Button
              type="button"
              variant="secondary"
              onClick={() => setConfirming(false)}
              disabled={pending}
            >
              Quay lại
            </Button>
            <Button
              type="button"
              onClick={save}
              isLoading={pending}
              disabled={pending}
            >
              Xác nhận lưu
            </Button>
          </>
        }
      >
        <p>Thay đổi có hiệu lực ngay khi lưu.</p>
      </Modal>
    </div>
  );
}
