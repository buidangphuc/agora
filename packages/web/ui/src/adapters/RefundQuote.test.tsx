import { UndoChannel } from "@fe-platform/contract/platform/order/v1/order_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { violations } from "../testing/axe";
import { RefundQuote } from "./RefundQuote";

const full = {
  asked: 150000,
  goods: 100000,
  shipping: 30000,
  money: 110000,
  xu: 20000,
  platformVoucher: 15000,
  channel: UndoChannel.PROVIDER,
};

const lines = (container: HTMLElement) =>
  [...container.querySelectorAll("dt")].map((dt) => [
    dt.textContent,
    dt.nextElementSibling?.textContent,
  ]);

describe("RefundQuote", () => {
  it("shows every part of the refund", async () => {
    const { container } = render(<RefundQuote quote={full} />);
    expect(lines(container)).toEqual([
      ["Tiền hàng", "100.000đ"],
      ["Phí vận chuyển", "30.000đ"],
      ["Voucher sàn thu lại", "15.000đ"],
      ["Người mua nhận lại", "110.000đ và 20.000 xu"],
    ]);
    expect(container).toHaveTextContent(
      "Agora hoàn cho người mua. Ví của người bán bị trừ khi khoản hoàn được ghi sổ.",
    );
    expect(await violations(container)).toEqual([]);
  });

  it("says that the seller pays a cash refund by hand", () => {
    const { container } = render(
      <RefundQuote quote={{ ...full, channel: UndoChannel.SELLER_CASH }} />,
    );
    expect(container).toHaveTextContent(
      "Người bán trả tiền mặt cho người mua. Agora không chuyển khoản tiền này.",
    );
    expect(container).toHaveTextContent(
      "Ví của người bán bị trừ thêm 35.000đ.",
    );
  });

  it("draws no line for a missing part", () => {
    const { container } = render(
      <RefundQuote
        quote={{ money: 110000, xu: 0, channel: UndoChannel.PROVIDER }}
      />,
    );
    expect(lines(container)).toEqual([["Người mua nhận lại", "110.000đ"]]);
    expect(container).not.toHaveTextContent(/(^|[^.\d])0đ/);
  });

  it.each([
    [0, "NOTHING_DUE" as const],
    [50000, "NOTHING_MORE" as const],
  ])("says why nothing comes back when %i was asked", (asked, name) => {
    const { container } = render(
      <RefundQuote
        quote={{ asked, money: 0, xu: 0, channel: UndoChannel.PROVIDER }}
      />,
    );
    expect(lines(container)).toEqual([]);
    expect(container.textContent).toBe(labelOf("undoFact", name));
  });
});

describe("RefundQuote for the seller", () => {
  it("speaks to the seller who pays the cash and the rest", () => {
    const { container } = render(
      <RefundQuote
        reader="seller"
        quote={{ ...full, channel: UndoChannel.SELLER_CASH }}
      />,
    );
    expect(container).toHaveTextContent(
      "Bạn sẽ trả 110.000đ tiền mặt cho người mua. Agora không chuyển khoản tiền này.",
    );
    expect(container).toHaveTextContent("Ví của bạn bị trừ thêm 35.000đ.");
    expect(container).not.toHaveTextContent("người bán");
  });

  it("speaks to the seller whose wallet pays an online refund", () => {
    const { container } = render(<RefundQuote reader="seller" quote={full} />);
    expect(container).toHaveTextContent(
      "Agora hoàn cho người mua. Ví của bạn bị trừ khi khoản hoàn được ghi sổ.",
    );
  });
});
