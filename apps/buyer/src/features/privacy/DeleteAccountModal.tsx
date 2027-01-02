"use client";

import { useEffect, useState } from "react";

import { ConfirmDialog } from "@fe-platform/ui/adapters/ConfirmDialog";
import { Input } from "@fe-platform/ui/adapters/Input";
import { requestDeletionAction } from "./actions";

export function DeleteAccountModal({
  isOpen,
  onClose,
  onScheduled,
}: {
  isOpen: boolean;
  onClose: () => void;
  onScheduled: (eraseAfter?: string) => void;
}) {
  const [password, setPassword] = useState("");
  useEffect(() => {
    if (!isOpen) setPassword("");
  }, [isOpen]);

  async function submit() {
    const res = await requestDeletionAction(password);
    setPassword("");
    if (!res.ok) return { ok: false as const, error: res.error };
    onScheduled(res.data?.eraseAfter);
    return { ok: true as const };
  }

  return (
    <ConfirmDialog
      isOpen={isOpen}
      onClose={onClose}
      title="Xóa tài khoản?"
      consequence="Nhập mật khẩu để xác nhận. Tài khoản sẽ bị xóa sau thời gian chờ và bạn có thể hủy trước đó."
      confirmText="Xác nhận xóa"
      cancelText="Đóng"
      tone="danger"
      disabled={password === ""}
      onConfirm={submit}
    >
      <Input
        label="Mật khẩu"
        type="password"
        autoComplete="current-password"
        value={password}
        onChange={(e) => setPassword(e.target.value)}
      />
    </ConfirmDialog>
  );
}
