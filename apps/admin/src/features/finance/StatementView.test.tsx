import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import {
  WalletEntryStatus,
  WalletTransactionType,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { violations } from "@fe-platform/ui/testing/axe";

vi.mock("next/navigation", () => ({
  useRouter: () => ({ refresh: vi.fn() }),
}));

import type { StatementDetail } from "@/lib/gateway/payments";
import type { LedgerRow } from "@/lib/gateway/wallets";
import { formatMoney } from "@fe-platform/contract/views/money";

import { StatementView } from "./StatementView";
import { ledgerTypeLabel } from "./domain/ledgerLabels";

afterEach(cleanup);

const entry = (
  id: string,
  type: WalletTransactionType,
  amount: number,
): LedgerRow => ({
  id,
  type,
  status: WalletEntryStatus.COMPLETED,
  amount,
  referenceId: `ref-${id}`,
  createdAt: "2026-12-01T17:30:00.000Z",
  batchId: "sale:o-1",
  orderId: "o-1",
  batchAmount: 0,
});

const totals = [
  { type: WalletTransactionType.ORDER_SETTLEMENT, amount: 479000 },
  { type: WalletTransactionType.COMMISSION, amount: -22350 },
  { type: WalletTransactionType.COMMISSION_REVERSAL, amount: 1125 },
  { type: WalletTransactionType.REFUND_DEDUCTION, amount: -18276 },
];

const statement: StatementDetail = {
  orderId: "o-1",
  sellerId: "seller-1",
  entries: totals.map((t, i) => entry(`e${i}`, t.type, t.amount)),
  totals,
  net: 439499,
  commissionRatePercent: 5,
  xuCredited: 37000,
  releasedAt: "",
  cash: null,
  otherSellerIds: [],
};

const show = (patch: Partial<StatementDetail> = {}, linkSellers = true) =>
  render(
    <StatementView
      result={{ status: "ok", statement: { ...statement, ...patch } }}
      linkSellers={linkSellers}
    />,
  );

describe("StatementView", () => {
  it("shows the totals and the entries of the answer", async () => {
    const held = show();
    const table = screen.getByRole("table", { name: "Bút toán của đơn" });
    expect(within(table).getAllByRole("row")).toHaveLength(5);
    for (const t of totals) {
      expect(screen.getAllByText(ledgerTypeLabel(t.type))).toHaveLength(2);
    }
    for (const text of [
      formatMoney(479000),
      formatMoney(439499),
      formatMoney(37000),
      "Người bán thực nhận",
      "Trong đó trả bằng xu",
      "Tỷ lệ hoa hồng",
      "5%",
      "Tiền của đơn này còn đang bị giữ",
    ]) {
      expect(screen.getAllByText(text).length).toBeGreaterThan(0);
    }
    expect(screen.getByRole("link", { name: "seller-1" })).toHaveAttribute(
      "href",
      "/admin/wallets?seller=seller-1",
    );
    expect(await violations(held.container)).toEqual([]);
    cleanup();

    show({
      releasedAt: "2026-12-08T17:30:00.000Z",
      commissionRatePercent: 0,
      xuCredited: 0,
    });
    expect(screen.getByText("Hết giữ từ 2026-12-09 00:30")).toBeVisible();
    expect(screen.queryByText("Tỷ lệ hoa hồng")).toBeNull();
    expect(screen.queryByText("Trong đó trả bằng xu")).toBeNull();
  });

  it("names the voucher part taken back and the compensation", () => {
    const more = [
      { type: WalletTransactionType.PLATFORM_VOUCHER_CLAWBACK, amount: -2518 },
      { type: WalletTransactionType.COMPENSATION, amount: 21393 },
    ];
    show({ totals: more, entries: [], net: 456650 });
    for (const t of more) {
      expect(screen.getByText(ledgerTypeLabel(t.type))).toBeInTheDocument();
    }
    for (const amount of [-2518, 21393, 456650]) {
      expect(
        screen.getByText(formatMoney(amount), { selector: "dd, dd *" }),
      ).toBeInTheDocument();
    }
  });

  it("names the cash of a cash order", async () => {
    const { container } = show({
      entries: [],
      totals: [],
      net: 0,
      commissionRatePercent: 0,
      xuCredited: 0,
      cash: { received: 500000, givenBack: 20000 },
    });
    expect(
      screen.getByText(
        `Người bán đã nhận ${formatMoney(500000)} tiền mặt của đơn này. Khoản này không đi qua ví.`,
      ),
    ).toBeVisible();
    expect(
      screen.getByText(`Đã trả lại người mua ${formatMoney(20000)} tiền mặt.`),
    ).toBeVisible();
    expect(screen.getByText(formatMoney(0))).toBeVisible();
    expect(
      screen.getByText("Đơn này không có bút toán nào qua ví."),
    ).toBeVisible();
    expect(screen.queryByText("Tiền của đơn")).toBeNull();
    expect(screen.queryByRole("table")).toBeNull();
    expect(await violations(container)).toEqual([]);
    cleanup();

    show({ cash: { received: 500000, givenBack: 0 } });
    expect(screen.queryByText(/Đã trả lại người mua/)).toBeNull();
  });

  it("names the other sellers of an order", async () => {
    const linked = show({ otherSellerIds: ["seller-2"] });
    expect(
      screen.getByText("Đơn này còn có bút toán của người bán khác:"),
    ).toBeVisible();
    expect(screen.getByRole("link", { name: "seller-2" })).toHaveAttribute(
      "href",
      "/admin/wallets?seller=seller-2",
    );
    expect(screen.getByRole("link", { name: "seller-1" })).toBeInTheDocument();
    expect(screen.getByText(formatMoney(439499))).toBeInTheDocument();
    expect(await violations(linked.container)).toEqual([]);
    cleanup();

    show({ otherSellerIds: ["seller-2"] }, false);
    expect(screen.getByText("seller-2")).toBeVisible();
    expect(screen.queryByRole("link")).toBeNull();
  });

  it("tells an order without a settlement from a failed read", async () => {
    const none = render(
      <StatementView result={{ status: "not_found" }} linkSellers />,
    );
    expect(screen.getByText("Đơn chưa được đối soát vào ví.")).toBeVisible();
    expect(await violations(none.container)).toEqual([]);
    cleanup();

    const failed = render(
      <StatementView result={{ status: "unavailable" }} linkSellers />,
    );
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Chưa tải được đối soát thanh toán. Vui lòng thử lại sau.",
    );
    expect(screen.queryByText(/bút toán/)).toBeNull();
    expect(await violations(failed.container)).toEqual([]);
  });
});
