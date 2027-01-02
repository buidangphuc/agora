"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { useState } from "react";

import { bulkShipOrdersAction } from "@/features/order/actions";
import type { ViewOrder } from "@/lib/gateway/orders";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { useBulkShipSelection } from "./BulkShipSelection";

interface Row {
  orderId: string;
  ok: boolean;
  error?: string;
}

export function BulkShipModal({
  orders,
  isOpen,
  onClose,
}: {
  orders: ViewOrder[];
  isOpen: boolean;
  onClose: () => void;
}) {
  const { selected, setSelected } = useBulkShipSelection();
  const [results, setResults] = useState<Row[] | null>(null);
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();

  const chosen = orders.filter((o) => selected.includes(o.id));

  async function submit() {
    setError("");
    const ran = await run(() => bulkShipOrdersAction(chosen.map((o) => o.id)));
    if (!ran.ok) return;
    const res = ran.value;
    if (!res.ok) {
      setError(res.error);
      return;
    }
    const rows = (res.data?.results ?? []) as Row[];
    setResults(rows);
    setSelected(rows.filter((r) => !r.ok).map((r) => r.orderId));
    if (rows.every((r) => r.ok)) toast.success("Đã bàn giao vận chuyển");
    onClose();
  }

  function close() {
    if (pending) return;
    setError("");
    onClose();
  }

  return (
    <>
      {results && (
        <section aria-label="Kết quả gửi hàng loạt" className="w-full">
          {results.some((r) => !r.ok) && (
            <p role="alert" className="text-sm text-danger">
              {results.filter((r) => !r.ok).length} đơn chưa gửi được
            </p>
          )}
          <ul className="space-y-1">
            {results.map((r) => (
              <li key={r.orderId} className="text-sm">
                <span className="font-medium">#{r.orderId.slice(0, 8)}</span>{" "}
                {r.ok ? (
                  <span>Đã gửi</span>
                ) : (
                  <span className="text-danger">{r.error}</span>
                )}
              </li>
            ))}
          </ul>
          <Button size="xs" variant="ghost" onClick={() => setResults(null)}>
            Ẩn kết quả
          </Button>
        </section>
      )}
      <Modal
        isOpen={isOpen}
        onClose={close}
        size="md"
        title="Gửi hàng loạt"
        description="Các đơn sẽ chuyển sang trạng thái Đang giao hàng."
        footer={
          <>
            <Button variant="outline" onClick={close} disabled={pending}>
              Hủy
            </Button>
            <Button
              onClick={submit}
              isLoading={pending}
              disabled={chosen.length === 0}
            >
              Xác nhận gửi hàng loạt
            </Button>
          </>
        }
      >
        <div className="space-y-3">
          <ul aria-label="Các đơn sẽ gửi" className="space-y-1 text-sm">
            {chosen.map((o) => (
              <li key={o.id}>
                #{o.id.slice(0, 8)} · {o.recipientName}
              </li>
            ))}
          </ul>
          {error && (
            <p role="alert" className="text-sm text-danger">
              {error}
            </p>
          )}
        </div>
      </Modal>
    </>
  );
}
