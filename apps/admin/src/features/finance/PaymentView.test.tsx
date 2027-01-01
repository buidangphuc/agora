import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import {
  PaymentMethod,
  PaymentRefundSource,
  PaymentStatus,
  ProviderRefundStatus,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { violations } from "@fe-platform/ui/testing/axe";

import type { PaymentDetail } from "@/lib/gateway/payments";

import { PaymentView } from "./PaymentView";

vi.mock("./goodwillActions", () => ({ createGoodwillRefundAction: vi.fn() }));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn() }),
}));

afterEach(cleanup);

const payment: PaymentDetail = {
  id: "p-1",
  orderId: "o-1",
  buyerId: "buyer-1",
  method: PaymentMethod.MOCK_MOMO,
  status: PaymentStatus.PARTIALLY_REFUNDED,
  amount: 392000,
  xuAmount: 37000,
  refundedAmount: 18276,
  refundedXu: 1724,
  remainder: 0,
  refundable: false,
  refunds: [],
};

describe("PaymentView", () => {
  it("shows a payment without a violation", async () => {
    const { container } = render(
      <PaymentView payment={payment} linkBuyer={false} refund="none" />,
    );
    expect(await violations(container)).toEqual([]);
  });

  it("writes xu as xu", () => {
    render(
      <PaymentView
        payment={payment}
        linkBuyer={false}
        refund="none"
      />,
    );
    expect(screen.getByText("37.000 xu")).toBeInTheDocument();
    expect(screen.getByText("1.724 xu")).toBeInTheDocument();
  });

  it("calls a booked refund booked", () => {
    render(
      <PaymentView
        payment={{
          ...payment,
          status: PaymentStatus.PARTIALLY_REFUNDED,
          refunds: [
            {
              id: "r-1",
              source: PaymentRefundSource.RETURN,
              amount: 18276,
              xuAmount: 0,
              createdAt: "",
              providerStatus: ProviderRefundStatus.FAILED,
            },
          ],
        }}
        linkBuyer={false}
        refund="none"
      />,
    );
    for (const text of [
      "Đã chấp nhận hoàn một phần",
      "Đã ghi hoàn",
      "Đã ghi hoàn bằng xu",
    ]) {
      expect(screen.getByText(text)).toBeInTheDocument();
    }
    expect(screen.getAllByText("18.276đ")).toHaveLength(2);
    expect(screen.queryByText("Đã hoàn tiền")).toBeNull();
    expect(screen.queryByText("Đã hoàn")).toBeNull();
  });
});
