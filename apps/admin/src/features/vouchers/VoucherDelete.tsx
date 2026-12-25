"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";

import type { VoucherView } from "@/lib/gateway/vouchers";
import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Modal } from "@fe-platform/ui/adapters/Modal";

import { deleteVoucherAction } from "./actions";
import { isDeletable } from "./domain/voucherFormat";

export function VoucherDelete({
  voucher,
  now,
  toList = false,
}: {
  voucher: VoucherView;
  now: Date;
  toList?: boolean;
}) {
  const router = useRouter();
  const { isRunning: pending, run } = useAsyncAction();
  const [open, setOpen] = useState(false);
  const [error, setError] = useState("");

  if (!isDeletable(voucher, now)) return null;

  function close() {
    if (pending) return;
    setError("");
    setOpen(false);
  }

  async function onDelete() {
    if (pending) return;
    setError("");
    const result = await run(() => deleteVoucherAction(voucher.id));
    if (!result.ok) return;
    const res = result.value;
    if (!res.ok) {
      setError(res.error);
      return;
    }
    setOpen(false);
    if (toList) router.push("/admin/vouchers");
  }

  return (
    <>
      <Button variant="danger" size="sm" onClick={() => setOpen(true)}>
        Xoá voucher
      </Button>
      <Modal
        isOpen={open}
        onClose={close}
        title="Xoá voucher"
        description={`Voucher ${voucher.code} sẽ biến mất khỏi danh sách của sàn và của người mua. Đơn đã đặt vẫn giữ mức giảm. Thao tác này không hoàn tác được.`}
        footer={
          <>
            <Button variant="secondary" onClick={close} disabled={pending}>
              Quay lại
            </Button>
            <Button
              variant="danger"
              onClick={onDelete}
              isLoading={pending}
              disabled={pending}
            >
              Xác nhận xoá
            </Button>
          </>
        }
      >
        {error ? <Alert type="error" description={error} /> : null}
      </Modal>
    </>
  );
}
