"use client";

import { formatMoney } from "@/features/finance/domain/amounts";
import { useRouter } from "next/navigation";
import { useState } from "react";

import { reasonOptions } from "@/domain/reasonCodes";
import type { ProviderRefundRow } from "@/lib/gateway/providerRefunds";
import { RefundByHandReason } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { Button } from "@fe-platform/ui/adapters/Button";
import { ConfirmDialog } from "@fe-platform/ui/adapters/ConfirmDialog";
import { Input } from "@fe-platform/ui/adapters/Input";
import { type Reason, ReasonField } from "@fe-platform/ui/adapters/ReasonField";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";

import { BANK_REFERENCE_MAX, REFUND_NOTE_MAX } from "./domain/refundParams";
import {
  type ResolveRefundActionResult,
  refundPaidByHandAction,
  retryRefundAction,
} from "./refundActions";

const CODES = reasonOptions(RefundByHandReason, "refundByHandReason");
const NONE: Reason = { code: "", note: "" };

export function RefundRowControls({ refund }: { refund: ProviderRefundRow }) {
  const [open, setOpen] = useState<"retry" | "manual" | null>(null);
  const [reason, setReason] = useState(NONE);
  const [reference, setReference] = useState("");
  const [stale, setStale] = useState(false);
  const router = useRouter();
  const toast = useToast();
  const complete =
    reference.trim() !== "" &&
    reason.code !== "" &&
    (Number(reason.code) !== RefundByHandReason.OTHER ||
      reason.note.trim() !== "");

  async function settle(action: Promise<ResolveRefundActionResult>) {
    const res = await action;
    if (res.ok) toast.success(res.message);
    else if (res.handled) setStale(true);
    return res;
  }

  function close() {
    setOpen(null);
    if (stale) {
      setStale(false);
      router.refresh();
    }
  }

  return (
    <>
      <div className="flex gap-2">
        <Button size="sm" onClick={() => setOpen("retry")}>
          Gửi lại
        </Button>
        <Button
          size="sm"
          variant="outline"
          onClick={() => {
            setReason(NONE);
            setReference("");
            setOpen("manual");
          }}
        >
          Đã trả thủ công
        </Button>
      </div>
      <ConfirmDialog
        isOpen={open === "retry"}
        onClose={close}
        title="Gửi lại khoản hoàn tiền"
        consequence="Khoản hoàn được gửi lại sang cổng thanh toán."
        facts={[{ label: "Số tiền", value: formatMoney(refund.amount) }]}
        confirmText="Xác nhận gửi lại"
        onConfirm={() => settle(retryRefundAction(refund.id))}
      />
      <ConfirmDialog
        isOpen={open === "manual"}
        onClose={close}
        title="Ghi nhận trả tiền thủ công"
        consequence={`Chỉ xác nhận sau khi đã chuyển ${formatMoney(refund.amount)} cho người mua. Hệ thống sẽ không gửi khoản này nữa.`}
        confirmText="Xác nhận đã trả tiền"
        disabled={!complete}
        onConfirm={() =>
          settle(
            refundPaidByHandAction(
              refund.id,
              Number(reason.code),
              reason.note,
              reference,
            ),
          )
        }
      >
        <Input
          label="Mã giao dịch ngân hàng"
          value={reference}
          maxLength={BANK_REFERENCE_MAX}
          required
          autoComplete="off"
          onChange={(e) => setReference(e.target.value)}
        />
        <ReasonField
          codes={CODES}
          otherValue={String(RefundByHandReason.OTHER)}
          noteLimit={REFUND_NOTE_MAX}
          value={reason}
          onValueChange={setReason}
        />
      </ConfirmDialog>
    </>
  );
}
