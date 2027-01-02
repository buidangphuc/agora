"use client";

import type { QuoteResult, ViewQuote } from "@/lib/gateway/undos";
import { UndoChannel } from "@fe-platform/contract/platform/order/v1/order_pb";
import { fill } from "@fe-platform/contract/views/fill";
import { labelOf } from "@fe-platform/contract/views/labels";
import {
  formatMoney,
  formatParts,
  formatXu,
} from "@fe-platform/contract/views/money";
import { useAsyncAction } from "@fe-platform/ui";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import React, { useCallback, useEffect, useState } from "react";

import { quoteUndoAction } from "./actions";

function nothingLine({ money, xu, asked }: ViewQuote): string {
  if (money + xu > 0) return "";
  return labelOf("undoFact", asked > 0 ? "NOTHING_MORE" : "NOTHING_DUE");
}

function cashLines(quote: ViewQuote): string[] {
  const { money, xu, platformVoucher } = quote;
  const taken = [
    xu > 0 ? `${formatXu(xu)} trả lại cho người mua` : "",
    platformVoucher > 0 ? `${formatMoney(platformVoucher)} voucher sàn` : "",
  ].filter(Boolean);
  return [
    nothingLine(quote),
    money > 0
      ? `Bạn sẽ trả ${formatMoney(money)} tiền mặt cho người mua. Agora không chuyển khoản tiền này.`
      : "",
    taken.length
      ? `Ví của bạn bị trừ thêm ${formatMoney(xu + platformVoucher)}: ${taken.join(" và ")}.`
      : "",
  ].filter(Boolean);
}

function refundLines(quote: ViewQuote): string[] {
  if (quote.channel === UndoChannel.SELLER_CASH) return cashLines(quote);
  return [
    nothingLine(quote) ||
      `Hoàn ${formatParts(quote.money, quote.xu)} cho người mua. Ví của bạn bị trừ khi khoản hoàn được ghi sổ.`,
    quote.platformVoucher > 0
      ? `Agora thu lại ${formatMoney(quote.platformVoucher)} tiền voucher sàn.`
      : "",
  ].filter(Boolean);
}

function quoteLines(quote: ViewQuote): string[] {
  const { channel, money, xu, shipping } = quote;
  const lines = refundLines(quote);
  if (shipping === 0 || money + xu < shipping) return lines;
  const fee = formatMoney(shipping);
  if (channel === UndoChannel.SELLER_CASH && money < shipping) {
    return [
      ...lines,
      `Trong tổng tiền hoàn ${formatMoney(money + xu)} có ${fee} phí vận chuyển.`,
    ];
  }
  const [amount, ...rest] = lines;
  return [
    amount,
    fill(labelOf("undoFact", "SHIPPING"), { shipping: fee }).text,
    ...rest,
  ];
}

export function RefundConfirmDialog({
  orderId,
  returnId,
  isRunning,
  error,
  onClose,
  onConfirm,
}: {
  orderId: string;
  returnId: string;
  isRunning: boolean;
  error?: string;
  onClose: () => void;
  onConfirm: () => void;
}) {
  const [result, setResult] = useState<QuoteResult | null>(null);
  const { run } = useAsyncAction();

  const ask = useCallback(() => {
    setResult(null);
    void run(() =>
      quoteUndoAction({ orderId, returnId }).catch(
        (): QuoteResult => ({
          status: "unavailable",
        }),
      ),
    ).then((ran) => {
      if (ran.ok) setResult(ran.value);
    });
  }, [orderId, returnId, run]);

  useEffect(() => {
    ask();
  }, [ask]);

  return (
    <Modal
      isOpen
      onClose={onClose}
      size="sm"
      title="Hoàn tiền cho yêu cầu này?"
      description="Thao tác này không thể hoàn tác."
      footer={
        <>
          <Button variant="outline" disabled={isRunning} onClick={onClose}>
            Huỷ
          </Button>
          <Button
            data-testid="return-refund-confirm"
            isLoading={isRunning}
            disabled={result?.status !== "ok"}
            onClick={onConfirm}
          >
            Xác nhận hoàn tiền
          </Button>
        </>
      }
    >
      <div className="space-y-2 text-sm text-text-secondary" aria-live="polite">
        {result === null && <p>Đang tính số tiền hoàn…</p>}
        {result?.status === "ok" &&
          quoteLines(result.quote).map((line) => <p key={line}>{line}</p>)}
        {result?.status === "refused" && <p>{result.error}</p>}
        {result?.status === "unavailable" && (
          <>
            <p>Chưa tính được số tiền hoàn.</p>
            <Button variant="outline" size="sm" onClick={ask}>
              Thử lại
            </Button>
          </>
        )}
      </div>
      {error && (
        <p role="alert" className="mt-2 text-sm text-danger">
          {error}
        </p>
      )}
    </Modal>
  );
}
