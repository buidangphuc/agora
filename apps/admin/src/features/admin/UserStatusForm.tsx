"use client";

import { type FormEvent, useId, useRef, useState } from "react";

import type { UserStatusName } from "@/lib/gateway/users";
import { FIELD_LIMITS } from "@fe-platform/contract/field-limits";
import { Button } from "@fe-platform/ui/adapters/Button";
import {
  ConfirmDialog,
  type ConfirmResult,
} from "@fe-platform/ui/adapters/ConfirmDialog";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Select } from "@fe-platform/ui/adapters/Select";
import { Textarea } from "@fe-platform/ui/adapters/Textarea";

import { CALLER_STATUS_REASONS, statusReasonText } from "./domain/codeLabels";
import { STATUS_ORDER, userStatusText } from "./domain/userStatusLabel";

const BAN_WARNING =
  "Cấm sẽ hủy mọi đơn chưa giao của người bán này và hoàn tiền các đơn đã thanh toán. Bỏ cấm không khôi phục đơn đã hủy.";

export function UserStatusForm({
  userId,
  name,
  onSetStatus,
}: {
  userId: string;
  name: string;
  onSetStatus: (fd: FormData) => Promise<ConfirmResult>;
}) {
  const [picked, setPicked] = useState<UserStatusName>("active");
  const [sending, setSending] = useState<FormData | null>(null);
  const [open, setOpen] = useState(false);
  const fields = useId();
  const form = useRef<HTMLFormElement>(null);

  function ask(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSending(new FormData(event.currentTarget));
  }

  const reason = CALLER_STATUS_REASONS.find(
    (r) => String(r) === sending?.get("reason"),
  );
  const note = String(sending?.get("note") ?? "");
  const until = String(sending?.get("until") ?? "");

  return (
    <>
      <Button
        variant="outline"
        size="sm"
        aria-expanded={open}
        aria-controls={fields}
        onClick={() => setOpen(!open)}
      >
        Đổi trạng thái
      </Button>
      <div id={fields} hidden={!open} className="mt-3">
        <form
          ref={form}
          data-testid="users-status-form"
          className="flex flex-col gap-2"
          onSubmit={ask}
          onReset={() => setPicked("active")}
        >
          <input type="hidden" name="userId" value={userId} />
          <Select
            label="Trạng thái mới"
            name="status"
            value={picked}
            helperText={picked === "banned" ? BAN_WARNING : undefined}
            onChange={(e) => setPicked(e.target.value as UserStatusName)}
            options={STATUS_ORDER.map((s) => ({
              value: s,
              label: userStatusText(s),
            }))}
          />
          <Select
            label="Mã lý do"
            name="reason"
            options={[
              { value: "", label: "Chọn lý do" },
              ...CALLER_STATUS_REASONS.map((r) => ({
                value: String(r),
                label: statusReasonText(r),
              })),
            ]}
          />
          <Input label="Tạm khóa đến" name="until" type="datetime-local" />
          <Textarea
            label="Ghi chú (tối đa 500 ký tự)"
            name="note"
            limit={FIELD_LIMITS["identity.account_note"].max}
          />
          <Button type="submit">Cập nhật trạng thái</Button>
        </form>
      </div>
      <ConfirmDialog
        isOpen={sending !== null}
        onClose={() => setSending(null)}
        title="Cập nhật trạng thái"
        consequence={
          picked === "banned"
            ? BAN_WARNING
            : "Tài khoản đổi trạng thái ngay khi xác nhận."
        }
        facts={[
          { label: "Người dùng", value: name || userId },
          { label: "Trạng thái mới", value: userStatusText(picked) },
          {
            label: "Lý do",
            value:
              reason === undefined ? "Chưa chọn" : statusReasonText(reason),
          },
          ...(picked === "suspended" && until
            ? [{ label: "Tạm khóa đến", value: until.replace("T", " ") }]
            : []),
          ...(note ? [{ label: "Ghi chú", value: note }] : []),
        ]}
        confirmText="Xác nhận"
        disabled={reason === undefined}
        tone={picked === "active" ? "normal" : "danger"}
        onConfirm={async () => {
          if (!sending) return { ok: true };
          const res = await onSetStatus(sending);
          if (res.ok) {
            form.current?.reset();
            setOpen(false);
          }
          return res;
        }}
      />
    </>
  );
}
