import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import {
  ReturnKind,
  ReturnStatus,
  UndoMoneyState,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { violations } from "@fe-platform/ui/testing/axe";

import type { StaffReturnRow } from "@/lib/gateway/orders";

import { ReturnQueueView } from "./ReturnQueueView";
import { closeCashClaimAction } from "./actions";
import { parseReturnFilters } from "./domain/orderFilters";

vi.mock("./actions", () => ({
  decideReturnAction: vi.fn(),
  closeCashClaimAction: vi.fn(),
}));

afterEach(cleanup);

const row = (orderId: string, paidOnline: boolean): StaffReturnRow => ({
  id: `r-${orderId}`,
  orderId,
  buyerId: "b-1",
  sellerId: "s-1",
  reason: "Hàng lỗi",
  kind: ReturnKind.GOODS,
  refundAmount: 10000,
  status: ReturnStatus.APPROVED,
  createdAt: "2026-12-25T00:00:00.000Z",
  paidOnline,
  cashPart: 0,
  moneyState: UndoMoneyState.UNSPECIFIED,
});

const buttons = (orderId: string) =>
  within(screen.getByRole("row", { name: new RegExp(orderId) }))
    .queryAllByRole("button")
    .map((b) => b.textContent);

const queue = (rows: StaffReturnRow[], status = "approved") => (
  <ReturnQueueView
    rows={rows}
    nextCursor=""
    filters={parseReturnFilters({ status })}
    canDecide
    linkOrder={false}
  />
);

const CLOSE = "Đóng khoản tiền mặt";

const decided = (moneyState: UndoMoneyState): StaffReturnRow => ({
  ...row("cash", false),
  status: ReturnStatus.REFUND_DECIDED,
  cashPart: 30000,
  moneyState,
});

describe("ReturnQueueView", () => {
  it("names a goodwill refund and offers only its cash steps", async () => {
    const { container } = render(
      queue(
        [
          {
            ...decided(UndoMoneyState.SELLER_OWES),
            kind: ReturnKind.REFUND_ONLY,
            reason: "",
          },
        ],
        "refund_decided",
      ),
    );
    expect(screen.getByRole("row", { name: /cash/ })).toHaveTextContent(
      "Hoàn tiền thiện chí",
    );
    expect(buttons("cash")).toEqual([CLOSE]);
    expect(await violations(container)).toEqual([]);
  });

  it("offers the ending that fits the payment", () => {
    render(queue([row("online", true), row("cash", false)]));
    expect(buttons("online")).toEqual(["Từ chối", "Hoàn tiền"]);
    expect(buttons("cash")).toEqual(["Từ chối", "Hoàn tiền"]);
    expect(screen.queryByRole("link", { name: "online" })).toBeNull();
  });

  it.each([
    [UndoMoneyState.SELLER_OWES, "Người bán chưa trả", [CLOSE]],
    [UndoMoneyState.SELLER_SAYS_PAID, "Người bán báo đã trả", []],
    [UndoMoneyState.SELLER_OWES_RULED, "Phải trả theo phán quyết", [CLOSE]],
    [UndoMoneyState.CASH_DONE, "Đã xong", []],
    [UndoMoneyState.CASH_CLOSED, "Agora đã đóng", []],
  ])(
    "offers to close the cash only while it is owed: %s",
    async (state, text, expected) => {
      const { container } = render(queue([decided(state)], "decided"));
      expect(screen.getByRole("row", { name: /cash/ })).toHaveTextContent(text);
      expect(buttons("cash")).toEqual(expected);
      expect(await violations(container)).toEqual([]);
    },
  );

  it("closes the cash only with a note and shows a refusal", async () => {
    vi.mocked(closeCashClaimAction).mockResolvedValue({
      ok: false,
      error: "refused",
    });
    render(queue([decided(UndoMoneyState.SELLER_OWES)], "decided"));
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: CLOSE }));
    const dialog = screen.getByRole("dialog");
    const confirm = within(dialog).getByRole("button", { name: "Xác nhận" });
    await user.click(confirm);
    expect(dialog).toHaveTextContent("Vui lòng nhập ghi chú.");
    expect(closeCashClaimAction).not.toHaveBeenCalled();
    await user.type(within(dialog).getByLabelText("Ghi chú"), "không liên lạc");
    await user.click(confirm);
    await waitFor(() =>
      expect(closeCashClaimAction).toHaveBeenCalledWith(
        "r-cash",
        "không liên lạc",
      ),
    );
    await waitFor(() => expect(dialog).toHaveTextContent("refused"));
  });
});
