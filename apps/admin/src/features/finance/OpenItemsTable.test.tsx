import { violations } from "@fe-platform/ui/testing/axe";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { OpenItemRow } from "@/lib/gateway/reconciliationItems";
import { ReconciliationRule } from "@fe-platform/contract/platform/payment/v1/payment_pb";

import { OpenItemsTable } from "./OpenItemsTable";

vi.mock("./adjustmentActions", () => ({}));

const row = (id: string, over: Partial<OpenItemRow> = {}): OpenItemRow => ({
  item: { rule: ReconciliationRule.SETTLEMENT_ENTRY, subjectId: id },
  sellerId: "s-1",
  orderId: id,
  proposedAmount: -1000,
  bookingMissing: false,
  compareAgain: false,
  accountErased: false,
  otherItemFirst: false,
  firstSeen: "2026-12-01T17:30:00.000Z",
  ...over,
});

afterEach(cleanup);

describe("OpenItemsTable", () => {
  it("offers a correction only where one helps", async () => {
    render(
      <OpenItemsTable
        rows={[
          row("o-1"),
          row("o-2", { proposedAmount: 0 }),
          row("o-3", { bookingMissing: true, compareAgain: true }),
          row("o-4", { compareAgain: true, proposedAmount: 0 }),
          row("o-5", {
            otherItemFirst: true,
            proposedAmount: 0,
            item: { rule: ReconciliationRule.ORDER_ZERO, subjectId: "o-5" },
          }),
          row("o-6", { accountErased: true, proposedAmount: 1000 }),
          row("o-7", { accountErased: true }),
        ]}
        balance={null}
        showSeller
        linkOrders
        canAdjust
        now={Date.parse("2026-12-03T17:30:00.000Z")}
      />,
    );
    const cells = screen
      .getAllByRole("row")
      .slice(1)
      .map((r) => r.querySelector("td:last-child")?.textContent);
    expect(cells).toEqual([
      "Sửa sai lệch",
      "Không phải lỗi của ví. Hãy báo đội kỹ thuật.",
      "Chưa ghi sổ. Hãy gửi lại sự kiện.",
      "Số tiền chưa theo lần điều chỉnh hoặc đối soát mới nhất. Hãy chạy đối soát trước.",
      "Đơn này còn sai lệch khác. Hãy sửa sai lệch đó trước.",
      "Người bán đã xóa tài khoản, không thể cộng tiền.",
      "Sửa sai lệch",
    ]);
    const first = screen.getAllByRole("row")[1];
    expect(first).toHaveTextContent("Ghi có của đơn");
    expect(first).toHaveTextContent("-1.000đ");
    expect(first).toHaveTextContent("2 ngày");
    expect(screen.getAllByRole("row")[2]).toHaveTextContent("Ví đã đúng");
    expect(screen.getByRole("link", { name: "o-1" })).toHaveAttribute(
      "href",
      "/admin/orders/o-1",
    );
    expect(await violations(document.body)).toEqual([]);
  });

  it("says that there is nothing to correct", () => {
    render(
      <OpenItemsTable
        rows={[]}
        balance={0}
        showSeller={false}
        linkOrders={false}
        canAdjust
        now={0}
      />,
    );
    screen.getByText("Không có sai lệch nào cần điều chỉnh.");
    expect(screen.queryByText("Người bán")).toBeNull();
  });
});
