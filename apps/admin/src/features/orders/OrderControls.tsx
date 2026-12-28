"use client";

import { useState } from "react";

import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Select } from "@fe-platform/ui/adapters/Select";

import { ConfirmAction } from "@/features/staff/ConfirmAction";

import {
  completeOrderAction,
  createShipmentAction,
  forceCancelAction,
} from "./actions";

const CARRIERS = ["SPX", "GHN", "GHTK"];

export function OrderControls({
  orderId,
  canShip,
  canComplete,
  canCancel,
}: {
  orderId: string;
  canShip: boolean;
  canComplete: boolean;
  canCancel: boolean;
}) {
  const [carrier, setCarrier] = useState(CARRIERS[0] as string);
  const [tracking, setTracking] = useState("");
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();

  async function send(action: () => ReturnType<typeof completeOrderAction>) {
    if (pending) return;
    setError("");
    setMessage("");
    const ran = await run(action);
    if (!ran.ok) return;
    if (ran.value.ok) setMessage(ran.value.data.message);
    else setError(ran.value.error);
  }

  return (
    <div className="space-y-3">
      {message ? <Alert type="success" description={message} /> : null}
      {error ? <Alert type="error" description={error} /> : null}
      {canShip ? (
        <div className="flex flex-wrap items-end gap-3">
          <Select
            label="Đơn vị vận chuyển"
            value={carrier}
            onChange={(e) => setCarrier(e.target.value)}
            options={CARRIERS.map((c) => ({ value: c, label: c }))}
          />
          <Input
            label="Mã vận đơn"
            value={tracking}
            maxLength={128}
            onChange={(e) => setTracking(e.target.value)}
          />
          <Button
            type="button"
            isLoading={pending}
            disabled={pending}
            onClick={() =>
              send(() => createShipmentAction(orderId, carrier, tracking))
            }
          >
            Bàn giao vận chuyển
          </Button>
        </div>
      ) : null}
      <div className="flex flex-wrap gap-3">
        {canComplete ? (
          <Button
            type="button"
            variant="secondary"
            disabled={pending}
            onClick={() => send(() => completeOrderAction(orderId))}
          >
            Đánh dấu hoàn thành
          </Button>
        ) : null}
        {canCancel ? (
          <ConfirmAction
            label="Buộc hủy đơn"
            description="Đơn sẽ bị hủy và tồn kho được hoàn trả. Không thể hoàn tác."
            confirmLabel="Xác nhận hủy đơn"
            danger
            onConfirm={async () => {
              const result = await forceCancelAction(orderId);
              if (result.ok) setMessage(result.data.message);
              return result;
            }}
          />
        ) : null}
      </div>
    </div>
  );
}
