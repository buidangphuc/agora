"use client";

import { useRouter } from "next/navigation";
import { useId, useState } from "react";

import type { PayoutRow } from "@/lib/gateway/payouts";
import { PayoutFailure } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { useAsyncAction } from "@fe-platform/ui";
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
  const [reasonError, setReasonError] = useState("");
  const [error, setError] = useState("");
  const [stale, setStale] = useState(false);
  const [reread, setReread] = useState(false);
  const { isRunning: pending, error: thrown, run, reset } = useAsyncAction();
  const router = useRouter();
  const toast = useToast();
  const shortId = useId();
  const steps = STEPS[payout.status];
  if (!steps) return null;
  const blocked = payout.status === "PENDING" && !payout.canApprove;

  function show(next: PayoutStep) {
    reset();
    setError("");
    setReason("");
    setReasonError("");
    setStale(false);
    setReread(false);
    setStep(next);
  }

  function close() {
    if (pending) return;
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

  async function submit(action: () => Promise<PayoutActionResult>) {
    if (pending) return;
    setError("");
    const result = await run(action);
    if (!result.ok) return;
    const res = result.value;
    if (res.ok) {
      setStep(null);
      toast.success(res.message);
      onDone?.();
    } else if (res.handled) {
      setStep(null);
      toast.error(res.error);
      onDone?.();
    } else {
      setError(res.error);
      setStale(res.stale === true);
      setReread(res.reread === true);
    }
  }

  function confirm() {
    const { id } = payout;
    if (step === "approve") {
      void submit(() =>
        payout.sellerBanned
          ? approvePayoutAction(id, true)
          : approvePayoutAction(id),
      );
    } else if (step === "pay") {
      void submit(() => payPayoutAction(id));
    } else if (step === "returned") {
      void submit(() => failPayoutAction(id, PayoutFailure.RETURNED_BY_BANK));
    } else if (!reason) {
      setReasonError("Vui lòng chọn lý do.");
    } else if (step === "reject") {
      void submit(() => rejectPayoutAction(id, Number(reason)));
    } else {
      void submit(() => failPayoutAction(id, Number(reason)));
    }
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
        pending={pending}
        stale={stale}
        error={error || (thrown ? LOST : "")}
        reason={reason}
        reasonError={reasonError}
        onReason={(next) => {
          setReason(next);
          setReasonError("");
        }}
        onClose={close}
        onConfirm={confirm}
      />
    </>
  );
}
