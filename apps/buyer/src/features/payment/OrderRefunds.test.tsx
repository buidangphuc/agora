import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import type { ViewPaymentRefund } from "@/lib/gateway/payment";
import { ProviderRefundStatus as Status } from "@fe-platform/contract/platform/payment/v1/payment_pb";

import { OrderRefunds } from "./OrderRefunds";

const refund = (
  id: string,
  providerStatus: Status,
  amount = 120000,
  xuAmount = 0,
) => ({ id, amount, xuAmount, providerStatus }) as ViewPaymentRefund;

describe("OrderRefunds", () => {
  it("says whether the money is on its way or was sent", () => {
    render(
      <OrderRefunds
        refunds={[
          refund("a", Status.SUCCEEDED),
          refund("b", Status.SENT, 50000),
        ]}
      />,
    );
    expect(screen.getByText("Đã chuyển tiền về")).toBeInTheDocument();
    expect(screen.getByText("₫120.000")).toBeInTheDocument();
    expect(screen.getByText("Đang chuyển tiền về")).toBeInTheDocument();
    expect(screen.getByText("₫50.000")).toBeInTheDocument();
  });

  it.each([Status.REQUESTED, Status.FAILED])(
    "does not tell the buyer about a try that failed (%s)",
    (status) => {
      render(<OrderRefunds refunds={[refund("a", status)]} />);
      expect(screen.getByText("Đang chuyển tiền về")).toBeInTheDocument();
      expect(document.body.textContent).not.toMatch(/lỗi|thất bại/i);
    },
  );

  it("shows the money and the xu of each refund", () => {
    render(
      <OrderRefunds
        refunds={[
          refund("a", Status.SENT, 30000, 20000),
          refund("b", Status.UNSPECIFIED, 0, 10000),
        ]}
      />,
    );
    expect(screen.getByText("Đang chuyển tiền về")).toBeInTheDocument();
    expect(screen.getByText("₫30.000")).toBeInTheDocument();
    expect(screen.getAllByText("Đã hoàn xu")).toHaveLength(2);
    expect(screen.getByText("20.000 xu")).toBeInTheDocument();
    expect(screen.getByText("10.000 xu")).toBeInTheDocument();
    expect(screen.queryByText("₫0")).not.toBeInTheDocument();
  });

  it("shows nothing for a refund without a provider or without money", () => {
    const { container } = render(
      <OrderRefunds
        refunds={[refund("a", Status.UNSPECIFIED), refund("b", Status.SENT, 0)]}
      />,
    );
    expect(container).toBeEmptyDOMElement();
  });
});
