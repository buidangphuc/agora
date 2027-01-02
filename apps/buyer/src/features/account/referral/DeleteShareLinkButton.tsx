"use client";

import { useState } from "react";

import { Button } from "@fe-platform/ui/adapters/Button";
import { ConfirmDialog } from "@fe-platform/ui/adapters/ConfirmDialog";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";

import { deleteShareLinkAction } from "./actions";

export function DeleteShareLinkButton({ shortCode }: { shortCode: string }) {
  const [isOpen, setOpen] = useState(false);
  const toast = useToast();

  async function remove() {
    const res = await deleteShareLinkAction(shortCode);
    if (res.ok) toast.success("Đã xóa link.");
    return res;
  }

  return (
    <>
      <Button size="sm" variant="outline" onClick={() => setOpen(true)}>
        Xóa link
      </Button>
      <ConfirmDialog
        isOpen={isOpen}
        onClose={() => setOpen(false)}
        title="Xóa link đã chia sẻ"
        consequence="Người đã nhận link này sẽ không mở được nữa. Thao tác không hoàn tác được."
        facts={[{ label: "Link", value: `/s/${shortCode}` }]}
        confirmText="Xác nhận xóa"
        tone="danger"
        onConfirm={remove}
      />
    </>
  );
}
