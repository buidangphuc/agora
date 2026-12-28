"use client";

import { useState } from "react";

import { formatPrice } from "@/components/ui/format";
import type { PayoutRow } from "@/lib/gateway/payouts";
import { payoutBankName } from "@fe-platform/contract/views/payout-banks";
import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Descriptions } from "@fe-platform/ui/adapters/Descriptions";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";

import { REJECT_REASON_MAX, rejectReasonError } from "./domain/payoutParams";
import {
  type ResolvePayoutActionResult,
  completePayoutAction,
  rejectPayoutAction,
} from "./payoutActions";

type OpenDialog = "complete" | "reject" | null;

const fieldClass =
  "w-full rounded-md border border-border-strong bg-surface-card px-3 py-1.5 text-sm text-text-primary";

export function PayoutRowControls({ payout }: { payout: PayoutRow }) {
  const [dialog, setDialog] = useState<OpenDialog>(null);
  const [reason, setReason] = useState("");
  const [fieldError, setFieldError] = useState("");
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();
  const id = `payout-${payout.id}`;

  function show(next: OpenDialog) {
    setError("");
    setFieldError("");
    setReason("");
    setDialog(next);
  }

  function close() {
    if (!pending) setDialog(null);
  }

  async function submit(action: () => Promise<ResolvePayoutActionResult>) {
    if (pending) return;
    setError("");
    const result = await run(action);
    if (!result.ok) return;
    const res = result.value;
    if (res.ok) {
      setDialog(null);
      toast.success(res.message);
    } else if (res.handled) {
      setDialog(null);
      toast.error(res.error);
    } else {
      setError(res.error);
    }
  }

  function reject() {
    const invalid = rejectReasonError(reason);
    setFieldError(invalid ?? "");
    if (!invalid) void submit(() => rejectPayoutAction(payout.id, reason));
  }

  const cancel = (
    <Button variant="outline" onClick={close} disabled={pending}>
      Huỷ
    </Button>
  );
  const alert = error ? <Alert type="error" description={error} /> : null;

  return (
    <>
      <div className="flex gap-2">
        <Button
          size="sm"
          onClick={() => show("complete")}
          disabled={!payout.canComplete}
          aria-describedby={payout.canComplete ? undefined : `${id}-short`}
        >
          Hoàn tất
        </Button>
        <Button size="sm" variant="outline" onClick={() => show("reject")}>
          Từ chối
        </Button>
      </div>
      {payout.canComplete ? null : (
        <p id={`${id}-short`} className="mt-1 text-xs text-text-secondary">
          Số dư người bán không đủ, chỉ có thể từ chối.
        </p>
      )}
      <Modal
        isOpen={dialog === "complete"}
        onClose={close}
        size="sm"
        title="Hoàn tất yêu cầu rút tiền"
        description="Chỉ xác nhận sau khi đã chuyển tiền tới tài khoản này. Thao tác không hoàn tác được."
        footer={
          <>
            {cancel}
            <Button
              onClick={() =>
                submit(() =>
                  payout.sellerBanned
                    ? completePayoutAction(payout.id, true)
                    : completePayoutAction(payout.id),
                )
              }
              isLoading={pending}
              disabled={pending}
            >
              {payout.sellerBanned
                ? "Giải ngân cho người bị khoá"
                : "Xác nhận đã chuyển tiền"}
            </Button>
          </>
        }
      >
        <div className="space-y-3">
          {payout.sellerBanned ? (
            <Alert
              type="warning"
              description="Tài khoản người bán đã bị khoá. Chỉ giải ngân khi đã quyết định trả số tiền này."
            />
          ) : null}
          <Descriptions
            column={1}
            items={[
              {
                key: "amount",
                label: "Số tiền",
                children: formatPrice(payout.amount),
              },
              {
                key: "bank",
                label: "Ngân hàng",
                children: payoutBankName(payout.bankCode),
              },
              {
                key: "number",
                label: "Số tài khoản",
                children: payout.accountNumber,
              },
              {
                key: "name",
                label: "Chủ tài khoản",
                children: payout.accountName,
              },
            ]}
          />
          {alert}
        </div>
      </Modal>
      <Modal
        isOpen={dialog === "reject"}
        onClose={close}
        size="sm"
        title="Từ chối yêu cầu rút tiền"
        description="Số tiền được trả lại số dư của người bán. Người bán đọc được lý do này."
        footer={
          <>
            {cancel}
            <Button
              variant="danger"
              onClick={reject}
              isLoading={pending}
              disabled={pending}
            >
              Xác nhận từ chối
            </Button>
          </>
        }
      >
        <div className="space-y-3">
          <div className="flex flex-col gap-1">
            <label htmlFor={`${id}-reason`} className="text-xs">
              Lý do từ chối
            </label>
            <textarea
              id={`${id}-reason`}
              value={reason}
              maxLength={REJECT_REASON_MAX}
              required
              aria-invalid={fieldError ? true : undefined}
              aria-describedby={fieldError ? `${id}-error` : undefined}
              onChange={(e) => setReason(e.target.value)}
              className={fieldClass}
            />
          </div>
          {fieldError ? (
            <p id={`${id}-error`} className="text-sm text-danger">
              {fieldError}
            </p>
          ) : null}
          {alert}
        </div>
      </Modal>
    </>
  );
}
