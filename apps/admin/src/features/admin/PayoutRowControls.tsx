"use client";

import { unstable_rethrow, useRouter } from "next/navigation";
import { useId, useState } from "react";

import type { PayoutRow } from "@/lib/gateway/payouts";
import { PayoutFailure } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Link } from "@fe-platform/ui/adapters/Link";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";

import { PayoutDialog, type PayoutStep } from "./PayoutDialogs";
import {
  type PayoutActionResult,
  approvePayoutAction,
  failPayoutAction,
  payPayoutAction,
  rejectPayoutAction,
} from "./payoutActions";

const LOST =
  "Chưa nhận được kết quả. Vui lòng thử lại; gửi lại không xử lý hai lần.";

const STEPS: Partial<Record<PayoutRow["status"], [PayoutStep, string][]>> = {
  PENDING: [
    ["approve", "Duyệt"],
    ["reject", "Từ chối"],
  ],
  PROCESSING: [
    ["pay", "Đã chuyển tiền"],
    ["fail", "Chuyển không thành công"],
  ],
  COMPLETED: [["returned", "Ngân hàng trả lại tiền"]],
};

export function PayoutRowControls({
  payout,
  linkWallets,
  onDone,
}: {
  payout: PayoutRow;
  linkWallets: boolean;
  onDone?: () => void;
}) {
  const [step, setStep] = useState<PayoutStep | null>(null);
  const [reason, setReason] = useState("");
  const [stale, setStale] = useState(false);
  const [reread, setReread] = useState(false);
  const router = useRouter();
  const toast = useToast();
  const shortId = useId();
  const steps = STEPS[payout.status];
  if (!steps) return null;
  const blocked = payout.status === "PENDING" && !payout.canApprove;

  function show(next: PayoutStep) {
    setReason("");
    setStale(false);
    setReread(false);
    setStep(next);
  }

  function close() {
    setStep(null);
    if (stale) {
      setStale(false);
      router.refresh();
      onDone?.();
    } else if (reread) {
      setReread(false);
      onDone?.();
    }
  }

  function send(): Promise<PayoutActionResult> {
    const { id } = payout;
    if (step === "approve") {
      return payout.sellerBanned
        ? approvePayoutAction(id, true)
        : approvePayoutAction(id);
    }
    if (step === "pay") return payPayoutAction(id);
    if (step === "returned") {
      return failPayoutAction(id, PayoutFailure.RETURNED_BY_BANK);
    }
    return step === "reject"
      ? rejectPayoutAction(id, Number(reason))
      : failPayoutAction(id, Number(reason));
  }

  async function confirm() {
    let res: PayoutActionResult;
    try {
      res = await send();
    } catch (thrown) {
      unstable_rethrow(thrown);

      return { ok: false as const, error: LOST };
    }
    if (res.ok) {
      toast.success(res.message);
      onDone?.();
    } else if (res.handled) {
      toast.error(res.error);
      onDone?.();
      return { ok: true as const };
    } else {
      setStale(res.stale === true);
      setReread(res.reread === true);
    }
    return res;
  }

  const wallet = "ví người bán";

  return (
    <>
      <div className="flex gap-2">
        {steps.map(([next, label]) => {
          const off = next === "approve" && blocked;
          return (
            <Button
              key={next}
              size="sm"
              variant={
                next === "reject" || next === "fail" ? "outline" : "primary"
              }
              onClick={() => show(next)}
              disabled={off}
              aria-describedby={off ? shortId : undefined}
            >
              {label}
            </Button>
          );
        })}
      </div>
      {blocked ? (
        <p id={shortId} className="mt-1 text-xs text-text-secondary">
          {payout.accountErased ? (
            "Tài khoản nhận tiền đã bị xóa, chỉ có thể từ chối."
          ) : (
            <>
              Số dư có thể rút không đủ (tiền đã hoàn hoặc đang bị giữ). Hãy xem{" "}
              {linkWallets ? (
                <Link
                  href={`/admin/wallets?seller=${encodeURIComponent(payout.sellerId)}`}
                  variant="secondary"
                  size="xs"
                >
                  {wallet}
                </Link>
              ) : (
                wallet
              )}{" "}
              trước khi từ chối.
            </>
          )}
        </p>
      ) : null}
      <PayoutDialog
        step={step}
        payout={payout}
        stale={stale}
        reason={reason}
        onReason={setReason}
        onClose={close}
        onConfirm={confirm}
      />
    </>
  );
}
