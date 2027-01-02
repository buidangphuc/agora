"use client";

import { Button } from "@fe-platform/ui/adapters/Button";
import { ConfirmDialog } from "@fe-platform/ui/adapters/ConfirmDialog";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { useState } from "react";

import { clearCartAction } from "./actions";

export function ClearCartButton() {
  const [open, setOpen] = useState(false);
  const toast = useToast();

  async function clear() {
    const res = await clearCartAction();
    if (res.ok) toast.info("Đã làm trống giỏ hàng.");
    return res;
  }

  return (
    <>
      <Button variant="ghost" size="sm" onClick={() => setOpen(true)}>
        Xóa tất cả
      </Button>
      <ConfirmDialog
        isOpen={open}
        onClose={() => setOpen(false)}
        title="Xóa tất cả sản phẩm?"
        consequence="Toàn bộ sản phẩm trong giỏ sẽ bị xóa. Thao tác không thể hoàn tác."
        confirmText="Xóa giỏ hàng"
        tone="danger"
        onConfirm={clear}
      />
    </>
  );
}
