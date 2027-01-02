import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import {
  WalletTransactionType as Type,
  WalletEntryStatus,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { violations } from "@fe-platform/ui/testing/axe";

import type { ViewStatement } from "@/lib/gateway/payment";

import {
  OrderStatementCard,
  OrderStatementCardSkeleton,
} from "./OrderStatementCard";

const retryHref = "/seller/orders/o1";

function entry(id: string, type: Type, amount: number) {
  return {
    id,
    sellerId: "s1",
    type,
    amount,
    status: WalletEntryStatus.COMPLETED,
    createdAt: "5/1/2027",
    orderId: "o1",
  };
}

function statement(
  totals: [Type, number][],
  over: Partial<ViewStatement> = {},
): ViewStatement {
  return {
    entries: totals.map(([type, amount], i) => entry(`e${i}`, type, amount)),
    totals: totals.map(([type, amount]) => ({ type, amount })),
    net: totals.reduce((sum, [, amount]) => sum + amount, 0),
    commissionRatePercent: 5,
    xuCredited: 0,
    releasedAt: "",
    cash: null,
    ...over,
  };
}

const SETTLED: [Type, number][] = [
  [Type.ORDER_SETTLEMENT, 310000],
  [Type.COMMISSION, -14000],
];

function draw(value: ViewStatement) {
  return render(
    <OrderStatementCard
      read={{ status: "ok", statement: value }}
      retryHref={retryHref}
    />,
  );
}

const card = () => screen.getByTestId("order-statement-card");

function rows() {
  return Array.from(card().querySelectorAll("dt")).map((term) => [
    term.textContent,
    term.nextElementSibling?.textContent,
  ]);
}

describe("OrderStatementCard", () => {
  it("shows the totals, the net and the lines of an order", async () => {
    draw(statement(SETTLED, { releasedAt: "5/1/2027" }));
    expect(screen.getByText("Đối soát thanh toán")).toBeInTheDocument();
    expect(rows()).toEqual([
      ["Thanh toán đơn hàng", "310.000đ"],
      ["Phí hoa hồng (5%)", "-14.000đ"],
      ["Thực nhận qua ví", "296.000đ"],
    ]);
    expect(card()).toHaveTextContent(
      "Tiền của đơn này đã hết thời gian giữ từ 5/1/2027. Xem số tiền còn bị giữ ở trang ví.",
    );
    const table = screen.getByRole("table", { name: "Bút toán của đơn" });
    expect(
      within(table)
        .getAllByRole("columnheader")
        .map((cell) => cell.textContent),
    ).toEqual(["Loại", "Số tiền", "Trạng thái", "Ngày"]);
    expect(within(table).getAllByRole("row")).toHaveLength(3);
    expect(screen.queryByRole("link")).toBeNull();
    expect(await violations(document.body)).toEqual([]);
  });

  it("shows what a partial refund took and gave back", () => {
    draw(
      statement([
        ...SETTLED,
        [Type.COMMISSION_REVERSAL, 5600],
        [Type.REFUND_DEDUCTION, -124000],
      ]),
    );
    expect(rows()).toEqual([
      ["Thanh toán đơn hàng", "310.000đ"],
      ["Phí hoa hồng (5%)", "-14.000đ"],
      ["Hoàn phí hoa hồng", "5.600đ"],
      ["Hoàn tiền cho người mua", "-124.000đ"],
      ["Thực nhận qua ví", "177.600đ"],
    ]);
  });

  it("shows a sale without a commission with 0% and a zero amount", () => {
    draw(
      statement([[Type.ORDER_SETTLEMENT, 310000]], {
        commissionRatePercent: 0,
      }),
    );
    expect(rows()).toEqual([
      ["Thanh toán đơn hàng", "310.000đ"],
      ["Phí hoa hồng (0%)", "0đ"],
      ["Thực nhận qua ví", "310.000đ"],
    ]);
  });

  it("says what the seller of a cash order has in hand", () => {
    const { unmount } = draw(
      statement([], { cash: { received: 500000, givenBack: 0 } }),
    );
    expect(card()).toHaveTextContent(
      "Bạn đã nhận 500.000đ tiền mặt của đơn này. Khoản này không đi qua ví.",
    );
    expect(card()).toHaveTextContent("Đơn này không có bút toán nào qua ví.");
    expect(card()).not.toHaveTextContent("Thực nhận qua ví");
    expect(card()).not.toHaveTextContent("Bạn đã trả lại");
    expect(card()).not.toHaveTextContent("Đơn chưa được đối soát vào ví");
    expect(screen.queryByRole("table")).toBeNull();
    unmount();
    draw(statement([], { cash: { received: 500000, givenBack: 100000 } }));
    expect(card()).toHaveTextContent(
      "Bạn đã trả lại người mua 100.000đ tiền mặt.",
    );
  });

  it("keeps the cash out of the net of the wallet", () => {
    draw(
      statement([[Type.COMPENSATION, 30000]], {
        xuCredited: 20000,
        cash: { received: 500000, givenBack: 0 },
      }),
    );
    expect(card()).toHaveTextContent("Bạn đã nhận 500.000đ tiền mặt");
    expect(rows()).toEqual([
      ["Agora bù khoản hoàn", "30.000đ"],
      ["Thực nhận qua ví", "30.000đ"],
    ]);
    expect(card()).toHaveTextContent(
      "Khi bán, người mua đã trả 20.000đ của đơn này bằng xu.",
    );
  });

  it("names the xu of the sale, not a part of the net, after a full refund", () => {
    draw(
      statement([...SETTLED, [Type.REFUND_DEDUCTION, -296000]], {
        xuCredited: 37000,
      }),
    );
    expect(rows().at(-1)).toEqual(["Thực nhận qua ví", "0đ"]);
    expect(card()).toHaveTextContent(
      "Khi bán, người mua đã trả 37.000đ của đơn này bằng xu.",
    );
    expect(card()).not.toHaveTextContent("Trong đó");
  });

  it("writes a fractional commission rate with a decimal comma", () => {
    draw(statement(SETTLED, { commissionRatePercent: 2.5 }));
    expect(rows()[1]).toEqual(["Phí hoa hồng (2,5%)", "-14.000đ"]);
  });

  it("says whether the money of the order is held", () => {
    const held = draw(statement(SETTLED));
    expect(card()).toHaveTextContent(
      "Tiền của đơn này trong ví còn đang bị giữ.",
    );
    expect(card()).not.toHaveTextContent("hết thời gian giữ");
    expect(card()).not.toHaveTextContent("bằng xu");
    held.unmount();
    const released = draw(statement(SETTLED, { releasedAt: "5/1/2027" }));
    expect(card()).toHaveTextContent("đã hết thời gian giữ từ 5/1/2027.");
    expect(card()).not.toHaveTextContent("không còn bị giữ");
    expect(card()).not.toHaveTextContent("còn đang bị giữ");
    released.unmount();
    draw(
      statement([...SETTLED, [Type.REFUND_DEDUCTION, -296000]], {
        releasedAt: "5/1/2027",
      }),
    );
    expect(card()).not.toHaveTextContent("giữ");
  });

  it("shows an order that has only a correction", () => {
    draw(statement([[Type.ADJUSTMENT, 296000]]));
    expect(rows()).toEqual([
      ["Agora sửa bút toán", "296.000đ"],
      ["Thực nhận qua ví", "296.000đ"],
    ]);
    expect(card()).not.toHaveTextContent("Phí hoa hồng");
  });

  it("adds up to the net with a voucher part and a compensation", () => {
    draw(
      statement(
        [
          [Type.ORDER_SETTLEMENT, 479000],
          [Type.COMMISSION, -22350],
          [Type.PLATFORM_VOUCHER_CLAWBACK, -2518],
          [Type.COMPENSATION, 21393],
        ],
        { net: 475525 },
      ),
    );
    expect(rows()).toEqual([
      ["Thanh toán đơn hàng", "479.000đ"],
      ["Phí hoa hồng (5%)", "-22.350đ"],
      ["Thu hồi hỗ trợ mã giảm giá sàn", "-2.518đ"],
      ["Agora bù khoản hoàn", "21.393đ"],
      ["Thực nhận qua ví", "475.525đ"],
    ]);
  });

  it("says that an order has not settled and shows no amount", () => {
    render(
      <OrderStatementCard read={{ status: "none" }} retryHref={retryHref} />,
    );
    expect(card()).toHaveTextContent("Đơn chưa được đối soát vào ví");
    expect(card()).not.toHaveTextContent(/\d\s*đ/);
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("says that a statement could not be loaded and shows no amount", async () => {
    render(
      <OrderStatementCard
        read={{ status: "unavailable" }}
        retryHref={retryHref}
      />,
    );
    const alert = screen.getByRole("alert");
    expect(alert).toHaveTextContent("Chưa tải được đối soát thanh toán");
    expect(
      within(alert).getByRole("link", { name: "Thử lại" }),
    ).toHaveAttribute("href", retryHref);
    expect(card()).not.toHaveTextContent(/\d\s*đ/);
    expect(card()).not.toHaveTextContent("Đơn chưa được đối soát vào ví");
    expect(await violations(document.body)).toEqual([]);
  });

  it("has a skeleton", () => {
    render(<OrderStatementCardSkeleton />);
    expect(screen.getByTestId("statement-skeleton")).toHaveAttribute(
      "aria-busy",
      "true",
    );
  });
});
