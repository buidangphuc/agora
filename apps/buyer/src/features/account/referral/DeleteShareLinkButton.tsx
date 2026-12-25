"use client";

import { useState } from "react";

import { useAsyncAction } from "@fe-platform/ui";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";

import { deleteShareLinkAction } from "./actions";

const DELETE_ERROR = "Không xóa được link. Vui lòng thử lại.";

export function DeleteShareLinkButton({ shortCode }: { shortCode: string }) {
  const [isOpen, setOpen] = useState(false);
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();

  function close() {
    if (!pending) setOpen(false);
  }

  function confirm() {
    void run(async () => {
      try {
        const res = await deleteShareLinkAction(shortCode);
        setOpen(false);
        if (res.ok) toast.success("Đã xóa link.");
        else toast.error(res.error);
      } catch {
        toast.error(DELETE_ERROR);
      }
    });
  }

  return (
    <>
      <Button size="sm" variant="outline" onClick={() => setOpen(true)}>
        Xóa link
      </Button>
      <Modal
        isOpen={isOpen}
        onClose={close}
        size="sm"
        title="Xóa link đã chia sẻ"
        description="Người đã nhận link này sẽ không mở được nữa. Thao tác không hoàn tác được."
        footer={
          <>
            <Button variant="outline" onClick={close} disabled={pending}>
              Hủy
            </Button>
            <Button
              variant="danger"
              onClick={confirm}
              isLoading={pending}
              disabled={pending}
            >
              Xác nhận xóa
            </Button>
          </>
        }
      >
        <p className="font-mono text-sm">/s/{shortCode}</p>
      </Modal>
    </>
  );
}
