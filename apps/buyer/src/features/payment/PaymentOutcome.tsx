"use client";

import { unstable_rethrow } from "next/navigation";

import { type ReactNode, useEffect, useState } from "react";

import { Link } from "@fe-platform/ui/adapters/Link";
import { Result, type ResultStatus } from "@fe-platform/ui/adapters/Result";
import { Spin } from "@fe-platform/ui/adapters/Spin";

import { readAttemptAction } from "./actions";
import type { AttemptOutcome } from "./domain/attemptOutcome";

export const POLL_INTERVAL_MS = 2_000;
export const POLL_LIMIT = 45;

function Actions({ children }: { children: ReactNode }) {
  return (
    <div className="flex flex-col gap-3 sm:flex-row sm:flex-wrap sm:justify-center">
      {children}
    </div>
  );
}

const ordersLink = (
  <Link href="/account/orders" variant="primary" fullWidth="mobile">
    Xem đơn hàng
  </Link>
);

export function PaidResult() {
  return (
    <Result
      status="success"
      title="Thanh toán thành công"
      subTitle="Đơn hàng của bạn đã được thanh toán."
      extra={
        <Actions>
          {ordersLink}
          <Link href="/" variant="outline" fullWidth="mobile">
            Tiếp tục mua sắm
          </Link>
        </Actions>
      }
    />
  );
}

type Problem = Exclude<AttemptOutcome, "waiting" | "paid">;

const PROBLEMS: Record<
  Problem,
  { status: ResultStatus; title: string; text: string; again: boolean }
> = {
  partly: {
    status: "warning",
    title: "Một phần đơn hàng đã được thanh toán",
    text: "Có đơn hàng đã bị hủy hoặc đã được thanh toán trước đó. Số tiền của đơn đó sẽ được hoàn lại cho bạn.",
    again: false,
  },
  unused: {
    status: "warning",
    title: "Đơn hàng không còn chờ thanh toán",
    text: "Chúng tôi đã nhận được tiền nhưng đơn hàng đã bị hủy hoặc đã được thanh toán trước đó. Số tiền sẽ được hoàn lại cho bạn.",
    again: false,
  },
  failed: {
    status: "error",
    title: "Thanh toán thất bại",
    text: "Giao dịch chưa được thanh toán. Bạn có thể thử lại trước hạn thanh toán của đơn hàng.",
    again: true,
  },
  expired: {
    status: "warning",
    title: "Phiên thanh toán đã hết hạn",
    text: "Chúng tôi chưa nhận được tiền cho phiên thanh toán này.",
    again: true,
  },
  replaced: {
    status: "info",
    title: "Phiên thanh toán này đã được thay thế",
    text: "Bạn đã mở một phiên thanh toán khác cho đơn hàng này.",
    again: true,
  },
};

export function PaymentOutcome({
  attemptId,
  orderId,
  initial,
}: {
  attemptId: string;
  orderId: string;
  initial: AttemptOutcome;
}) {
  const [outcome, setOutcome] = useState(initial);
  const [polls, setPolls] = useState(0);
  const waiting = outcome === "waiting";
  const polling = waiting && polls < POLL_LIMIT;

  useEffect(() => {
    if (!polling) return;
    let live = true;
    const timer = setTimeout(async () => {
      const next = await readAttemptAction(attemptId).catch((thrown) => {
        unstable_rethrow(thrown);
        return "waiting" as const;
      });
      if (!live) return;
      setOutcome(next);
      setPolls(polls + 1);
    }, POLL_INTERVAL_MS);
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [attemptId, polling, polls]);

  if (outcome === "paid") return <PaidResult />;
  if (outcome === "waiting") {
    return (
      <div aria-live="polite" aria-busy={polling ? "true" : undefined}>
        <Result
          status="info"
          title="Đang chờ kết quả thanh toán"
          subTitle={
            polling
              ? "Chúng tôi đang chờ xác nhận từ đơn vị thanh toán. Vui lòng không thanh toán lại."
              : "Chưa có xác nhận từ đơn vị thanh toán. Nếu bạn đã trả tiền, đơn hàng sẽ tự cập nhật; vui lòng không thanh toán lại."
          }
          extra={
            <Actions>
              {polling ? <Spin /> : null}
              {ordersLink}
            </Actions>
          }
        />
      </div>
    );
  }
  const problem = PROBLEMS[outcome];
  return (
    <Result
      status={problem.status}
      title={problem.title}
      subTitle={problem.text}
      extra={
        <Actions>
          {problem.again ? (
            <Link
              href={`/checkout/pay/${encodeURIComponent(orderId)}`}
              variant="primary"
              fullWidth="mobile"
            >
              Thử lại
            </Link>
          ) : null}
          <Link
            href={
              problem.again
                ? `/account/orders/${encodeURIComponent(orderId)}`
                : "/account/orders"
            }
            variant={problem.again ? "outline" : "primary"}
            fullWidth="mobile"
          >
            Xem đơn hàng
          </Link>
        </Actions>
      }
    />
  );
}
