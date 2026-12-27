"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Checkbox } from "@fe-platform/ui/adapters/Checkbox";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { useState } from "react";

import { setStaffGroupsAction } from "./actions";

const SIGN_IN_AGAIN = "Người này sẽ phải đăng nhập lại";
const TAKES_EFFECT =
  "Quyền mới có hiệu lực trong vòng 15 phút hoặc khi đăng nhập lại.";

interface Group {
  id: string;
  name: string;
}

export function StaffGroupsForm({
  userId,
  memberName,
  current,
  groups,
}: {
  userId: string;
  memberName: string;
  current: readonly Group[];
  groups: readonly Group[];
}) {
  const [open, setOpen] = useState(false);
  const [selected, setSelected] = useState<string[]>([]);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  const removes = current.some((g) => !selected.includes(g.id));
  const adds = selected.some((id) => !current.some((g) => g.id === id));

  async function onSave() {
    setError("");
    const after = removes ? SIGN_IN_AGAIN : adds ? TAKES_EFFECT : "";
    const ran = await run(() =>
      setStaffGroupsAction({ userId, groupIds: selected }),
    );
    if (!ran.ok) return;
    if (!ran.value.ok) {
      setError(ran.value.error);
      return;
    }
    setOpen(false);
    setNotice(after);
  }

  return (
    <div className="flex flex-col gap-2">
      <Button
        type="button"
        variant="secondary"
        aria-label={`Đổi nhóm của ${memberName}`}
        onClick={() => {
          setSelected(current.map((g) => g.id));
          setError("");
          setNotice("");
          setOpen(true);
        }}
      >
        Đổi nhóm
      </Button>
      {notice ? <Alert type="info" description={notice} /> : null}
      <Modal
        isOpen={open}
        onClose={() => setOpen(false)}
        title={`Nhóm quyền của ${memberName}`}
        footer={
          <Button type="button" isLoading={pending} onClick={onSave}>
            Lưu nhóm
          </Button>
        }
      >
        <fieldset className="flex flex-col gap-2">
          <legend className="sr-only">Nhóm quyền</legend>
          {groups.map((g) => (
            <Checkbox
              key={g.id}
              label={g.name}
              checked={selected.includes(g.id)}
              onCheckedChange={(on) =>
                setSelected((ids) =>
                  on ? [...ids, g.id] : ids.filter((id) => id !== g.id),
                )
              }
            />
          ))}
        </fieldset>
        {removes ? <Alert type="warning" description={SIGN_IN_AGAIN} /> : null}
        {error ? <Alert type="error" description={error} /> : null}
      </Modal>
    </div>
  );
}
