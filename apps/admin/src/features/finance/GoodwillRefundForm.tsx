"use client";

import { type ReactNode, createContext, useContext, useState } from "react";

import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";

import { QuoteNotice } from "@/features/undos/QuoteNotice";
import { ReadFailure } from "@/features/undos/ReadFailure";
import { useQuote } from "@/features/undos/useQuote";

import { formatMoney, formatParts } from "./domain/amounts";
import {
  REFUND_BEARERS,
  REFUND_REASON_MAX,
  type RefundBearer,
  isRefundPart,
  refundReasonError,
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
  const [note, setNote] = useState("");
  const [bearer, setBearer] = useState<RefundBearer | null>(null);
  const [bearerError, setBearerError] = useState("");
  const [amountError, setAmountError] = useState("");
  const [noteError, setNoteError] = useState("");
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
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
    setNote("");
    setBearer(null);
    setBearerError("");
    setAmountError("");
    setNoteError("");
    setError("");
    again();
  }

  function close() {
    if (!pending) setOpened(null);
  }

  function review() {
    const wrongAmount = !(isRefundPart(goods) && isRefundPart(shipping))
      ? "Số tiền là số đồng nguyên, từ 0 trở lên."
      : goods + shipping === 0
        ? "Nhập tiền hàng hoặc phí vận chuyển cần hoàn."
        : "";
    const wrongNote = refundReasonError(note) ?? "";
    setAmountError(wrongAmount);
    setNoteError(wrongNote);
    const wrongBearer = bearer ? "" : "Vui lòng chọn người chịu khoản hoàn.";
    setBearerError(wrongBearer);
    if (!wrongAmount && !wrongNote && !wrongBearer) {
      setError("");
      setConfirming(true);
    }
  }

  async function submit() {
    if (pending || opened === null || bearer === null) return;
    setError("");
    const result = await run(() =>
      createGoodwillRefundAction(
        opened.orderId,
        opened.refundId,
        goods,
        shipping,
        note,
        bearer,
      ),
    );
    if (!result.ok) {
      setError(NO_ANSWER);
      return;
    }
    const res = result.value;
    if (res.ok) {
      setOpened(null);
      toast.success(res.message);
      return;
    }
    if (res.stale) {
      toast.error(res.error);
      setConfirming(false);
      again();
    }
    setError(res.error);
  }

  return (
    <Desk.Provider value={{ offer, open }}>
      {children}
      <Modal
        isOpen={opened !== null}
        onClose={close}
        size="sm"
        title="Hoàn tiền thiện chí"
        description="Hoàn tiền hàng và phí vận chuyển cho người mua."
        footer={
          confirming ? (
            <>
              <Button
                variant="outline"
                onClick={() => setConfirming(false)}
                disabled={pending}
              >
                Quay lại
              </Button>
              <Button
                onClick={submit}
                isLoading={pending}
                disabled={pending || quote === null}
              >
                Xác nhận hoàn tiền
              </Button>
            </>
          ) : (
            <>
              <Button variant="outline" onClick={close}>
                Huỷ
              </Button>
              <Button onClick={review} disabled={waiting}>
                Hoàn tiền
              </Button>
            </>
          )
        }
      >
        <div className="space-y-3">
          {confirming ? (
            <p>
              Hoàn <strong>{formatMoney(goods)}</strong> tiền hàng và{" "}
              <strong>{formatMoney(shipping)}</strong> phí vận chuyển cho người
              mua?{" "}
              {quote
                ? `Người mua nhận lại ${formatParts(quote.money, quote.xu)}. `
                : ""}
              Người chịu khoản hoàn: {bearer ? BEARERS[bearer] : ""}. Thao tác
              không hoàn tác được.
            </p>
          ) : (
            <>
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
                    <p>
                      Người mua nhận lại {formatParts(quote.money, quote.xu)}.
                    </p>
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
                aria-describedby={
                  bearerError ? `${id}-bearer-error` : undefined
                }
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
              <div className="flex flex-col gap-1">
                <label htmlFor={`${id}-note`} className="text-xs">
                  Lý do
                </label>
                <textarea
                  id={`${id}-note`}
                  value={note}
                  maxLength={REFUND_REASON_MAX}
                  required
                  aria-invalid={noteError ? true : undefined}
                  aria-describedby={noteError ? `${id}-note-error` : undefined}
                  onChange={(e) => setNote(e.target.value)}
                  className={fieldClass}
                />
                {noteError ? (
                  <p id={`${id}-note-error`} className="text-sm text-danger">
                    {noteError}
                  </p>
                ) : null}
              </div>
            </>
          )}
          {error ? <Alert type="error" description={error} /> : null}
        </div>
      </Modal>
    </Desk.Provider>
  );
}
