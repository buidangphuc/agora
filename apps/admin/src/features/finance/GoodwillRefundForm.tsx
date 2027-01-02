"use client";

import { unstable_rethrow } from "next/navigation";

import { type ReactNode, createContext, useContext, useState } from "react";

import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { ConfirmDialog } from "@fe-platform/ui/adapters/ConfirmDialog";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { type Reason, ReasonField } from "@fe-platform/ui/adapters/ReasonField";
import { RefundQuote } from "@fe-platform/ui/adapters/RefundQuote";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";

import { noteError, reasonOptions } from "@/domain/reasonCodes";
import { QuoteNotice } from "@/features/undos/QuoteNotice";
import { ReadFailure } from "@/features/undos/ReadFailure";
import { useQuote } from "@/features/undos/useQuote";

import { FIELD_LIMITS } from "@fe-platform/contract/field-limits";
import { GoodwillReason } from "@fe-platform/contract/platform/order/v1/order_pb";
import { formatMoney, formatParts } from "./domain/amounts";
import {
  REFUND_BEARERS,
  type RefundBearer,
  isRefundPart,
} from "./domain/financeParams";
import type { GoodwillOffer } from "./domain/goodwillOffer";

import { createGoodwillRefundAction } from "./goodwillActions";

const fieldClass =
  "w-full rounded-md border border-border-strong bg-surface-card px-3 py-1.5 text-sm text-text-primary";

const NO_ANSWER =
  "Chưa nhận được kết quả. Vui lòng thử lại ngay trên biểu mẫu này để không hoàn tiền hai lần. Nếu đã đóng, hãy tải lại trang và kiểm tra các lần hoàn tiền trước.";

const AMOUNTS = [
  ["goods", "Tiền hàng (đồng)"],
  ["shipping", "Phí vận chuyển (đồng)"],
] as const;

const BEARERS: Record<RefundBearer, string> = {
  seller: "Người bán",
  agora: "Agora",
};

const CODES = reasonOptions(GoodwillReason, "goodwillReason");
const NOTE_MAX = FIELD_LIMITS["order.goodwill_note"].max;
const NONE: Reason = { code: "", note: "" };

const amountOf = (text: string) =>
  /^\d+$/.test(text.trim()) ? Number(text.trim()) : Number.NaN;

const Desk = createContext<{ offer: GoodwillOffer; open: () => void } | null>(
  null,
);

export function GoodwillRefundButton() {
  const desk = useContext(Desk);
  if (!desk || desk.offer === "none") return null;
  if (desk.offer === "unavailable") {
    return <ReadFailure text="Chưa tính được số tiền hoàn." />;
  }
  return <Button onClick={desk.open}>Hoàn tiền</Button>;
}

export function GoodwillRefundForm({
  orderId,
  offer = "form",
  children = <GoodwillRefundButton />,
}: {
  orderId: string;
  offer?: GoodwillOffer;
  children?: ReactNode;
}) {
  const [opened, setOpened] = useState<{
    orderId: string;
    refundId: string;
  } | null>(null);
  const [confirming, setConfirming] = useState(false);
  const [amounts, setAmounts] = useState({ goods: "0", shipping: "0" });
  const [reason, setReason] = useState(NONE);
  const [bearer, setBearer] = useState<RefundBearer | null>(null);
  const [bearerError, setBearerError] = useState("");
  const [amountError, setAmountError] = useState("");
  const [reasonError, setReasonError] = useState("");
  const [error, setError] = useState("");
  const toast = useToast();
  const target = opened?.orderId ?? orderId;
  const id = `goodwill-refund-${target}`;
  const goods = amountOf(amounts.goods);
  const shipping = amountOf(amounts.shipping);
  const valid = isRefundPart(goods) && isRefundPart(shipping);
  const { result, again } = useQuote(
    target,
    opened !== null && valid ? { goods, shipping } : null,
  );
  const quote = result?.status === "ok" ? result.quote : null;
  const waiting = valid && goods + shipping > 0 && quote === null;

  function open() {
    setOpened({ orderId, refundId: globalThis.crypto.randomUUID() });
    setConfirming(false);
    setAmounts({ goods: "0", shipping: "0" });
    setReason(NONE);
    setBearer(null);
    setBearerError("");
    setAmountError("");
    setReasonError("");
    setError("");
    again();
  }

  function review() {
    const wrongAmount = !(isRefundPart(goods) && isRefundPart(shipping))
      ? "Số tiền là số đồng nguyên, từ 0 trở lên."
      : goods + shipping === 0
        ? "Nhập tiền hàng hoặc phí vận chuyển cần hoàn."
        : "";
    const wrongReason = !reason.code
      ? "Vui lòng chọn lý do."
      : (noteError(
          reason.note,
          Number(reason.code) === GoodwillReason.OTHER,
          NOTE_MAX,
        ) ?? "");
    setAmountError(wrongAmount);
    setReasonError(wrongReason);
    const wrongBearer = bearer ? "" : "Vui lòng chọn người chịu khoản hoàn.";
    setBearerError(wrongBearer);
    if (!wrongAmount && !wrongReason && !wrongBearer) {
      setError("");
      setConfirming(true);
    }
  }

  async function submit() {
    if (opened === null || bearer === null) {
      return { ok: false as const, error: NO_ANSWER };
    }
    let res: Awaited<ReturnType<typeof createGoodwillRefundAction>>;
    try {
      res = await createGoodwillRefundAction(
        opened.orderId,
        opened.refundId,
        goods,
        shipping,
        Number(reason.code),
        reason.note,
        bearer,
      );
    } catch (thrown) {
      unstable_rethrow(thrown);

      return { ok: false as const, error: NO_ANSWER };
    }
    if (res.ok) {
      setOpened(null);
      toast.success(res.message);
    } else if (res.stale) {
      setConfirming(false);
      setError(res.error);
      again();
    }
    return res;
  }

  return (
    <Desk.Provider value={{ offer, open }}>
      {children}
      <Modal
        isOpen={opened !== null && !confirming}
        onClose={() => setOpened(null)}
        size="sm"
        title="Hoàn tiền thiện chí"
        description="Hoàn tiền hàng và phí vận chuyển cho người mua."
        footer={
          <>
            <Button variant="outline" onClick={() => setOpened(null)}>
              Hủy
            </Button>
            <Button onClick={review} disabled={waiting}>
              Hoàn tiền
            </Button>
          </>
        }
      >
        <div className="space-y-3">
          {AMOUNTS.map(([key, label]) => (
            <div key={key} className="flex flex-col gap-1">
              <label htmlFor={`${id}-${key}`} className="text-xs">
                {label}
              </label>
              <input
                id={`${id}-${key}`}
                inputMode="numeric"
                value={amounts[key]}
                required
                aria-invalid={amountError ? true : undefined}
                aria-describedby={
                  amountError ? `${id}-amount-error` : undefined
                }
                onChange={(e) =>
                  setAmounts({ ...amounts, [key]: e.target.value })
                }
                className={fieldClass}
              />
            </div>
          ))}
          {quote ? (
            <div className="text-sm">
              <p>
                Còn hoàn được: {formatMoney(quote.goodsLeft)} tiền hàng,{" "}
                {formatMoney(quote.shippingLeft)} phí vận chuyển.
              </p>
              {goods + shipping > 0 ? (
                <p>Người mua nhận lại {formatParts(quote.money, quote.xu)}.</p>
              ) : null}
            </div>
          ) : valid ? (
            <QuoteNotice result={result} onRetry={again} />
          ) : null}
          {amountError ? (
            <p id={`${id}-amount-error`} className="text-sm text-danger">
              {amountError}
            </p>
          ) : null}
          <fieldset
            className="flex gap-4 text-sm"
            aria-describedby={bearerError ? `${id}-bearer-error` : undefined}
          >
            <legend className="text-xs">Ai chịu khoản hoàn này?</legend>
            {REFUND_BEARERS.map((value) => (
              <label key={value} className="flex items-center gap-1">
                <input
                  type="radio"
                  name={`${id}-bearer`}
                  value={value}
                  required
                  checked={bearer === value}
                  onChange={() => setBearer(value)}
                />
                {BEARERS[value]}
              </label>
            ))}
          </fieldset>
          {bearerError ? (
            <p id={`${id}-bearer-error`} className="text-sm text-danger">
              {bearerError}
            </p>
          ) : null}
          <ReasonField
            codes={CODES}
            otherValue={String(GoodwillReason.OTHER)}
            noteLimit={NOTE_MAX}
            value={reason}
            onValueChange={setReason}
          />
          {reasonError ? (
            <p className="text-sm text-danger">{reasonError}</p>
          ) : null}
          {error ? <Alert type="error" description={error} /> : null}
        </div>
      </Modal>
      <ConfirmDialog
        isOpen={opened !== null && confirming}
        onClose={() => setConfirming(false)}
        title="Hoàn tiền thiện chí"
        consequence={`Hoàn ${formatMoney(goods)} tiền hàng và ${formatMoney(shipping)} phí vận chuyển cho người mua. Thao tác không hoàn tác được.`}
        facts={[
          {
            label: "Người chịu khoản hoàn",
            value: bearer ? BEARERS[bearer] : "",
          },
        ]}
        confirmText="Xác nhận hoàn tiền"
        disabled={quote === null}
        onConfirm={submit}
      >
        {quote ? <RefundQuote quote={quote} /> : null}
      </ConfirmDialog>
    </Desk.Provider>
  );
}
