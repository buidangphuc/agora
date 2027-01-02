import { violations } from "@fe-platform/ui/testing/axe";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { AdjustmentRow } from "@/lib/gateway/adjustments";
import {
  AdjustmentReason,
  ReconciliationRule,
  WalletTransactionType,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";

import { AdjustmentButton, AdjustmentDesk } from "./AdjustmentDesk";
import type { AdjustmentTarget } from "./domain/adjustment";

const actions = vi.hoisted(() => ({
  createAdjustmentAction: vi.fn(),
  walletNowAction: vi.fn(),
  furtherItemsAction: vi.fn(),
}));
vi.mock("./adjustmentActions", () => actions);
const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));

const line: AdjustmentTarget = {
  kind: "line",
  sellerId: "s-1",
  batchId: "sale:o-1",
  orderId: "o-1",
  type: WalletTransactionType.ORDER_SETTLEMENT,
  amount: -25000,
  batchAmount: 475000,
  balance: 475000,
};
const item: AdjustmentTarget = {
  kind: "item",
  sellerId: "s-1",
  item: { rule: ReconciliationRule.UNDO_BATCH, subjectId: "o-1/u-1" },
  orderId: "o-1",
  proposedAmount: -1000,
  balance: 0,
};
const repaid: AdjustmentTarget = {
  kind: "repaid",
  sellerId: "s-1",
  debt: 20000,
  balance: -20000,
};
const others = [
  { rule: ReconciliationRule.SETTLEMENT_ENTRY, subjectId: "o-1" },
  { rule: ReconciliationRule.COD_SHARE, subjectId: "o-1" },
];
const colleague: AdjustmentRow = {
  id: "a-9",
  sellerId: "s-1",
  orderId: "",
  amount: 20000,
  reason: AdjustmentReason.DEBT_REPAID,
  batchId: "",
  item: null,
  createdAt: "2026-12-01T17:30:00.000Z",
};

const show = (target: AdjustmentTarget) => {
  cleanup();
  render(
    <AdjustmentDesk>
      <AdjustmentButton target={target}>Mở</AdjustmentButton>
    </AdjustmentDesk>,
  );
  press("Mở");
};
const button = (name: string) => screen.getByRole("button", { name });
const press = (name: string) => fireEvent.click(button(name));
const dialog = () => screen.getByRole("dialog");
const amount = () => screen.getByLabelText("Số tiền (đồng)");
const type = (value: string) =>
  fireEvent.change(amount(), { target: { value } });
const sent = (i = 0) => actions.createAdjustmentAction.mock.calls[i]?.[0];
const confirm = async (name: string) => {
  press("Tiếp tục");
  press(name);
  await waitFor(() =>
    expect(actions.createAdjustmentAction).toHaveBeenCalled(),
  );
};

beforeEach(() => {
  vi.clearAllMocks();
  actions.createAdjustmentAction.mockResolvedValue({
    ok: true,
    message: "Đã ghi điều chỉnh.",
    settledItems: [],
  });
  actions.walletNowAction.mockResolvedValue({
    ok: true,
    balance: 0,
    corrections: [colleague],
  });
  actions.furtherItemsAction.mockResolvedValue({ ok: true, items: [] });
});
afterEach(cleanup);

describe("AdjustmentDesk", () => {
  it("corrects the batch of a line", async () => {
    show(line);
    expect(screen.getByLabelText("Trừ khỏi ví")).toBeChecked();
    expect(amount()).toHaveValue("475000");
    expect(dialog()).toHaveTextContent("Số dư ví: 475.000đ");
    expect(dialog()).toHaveTextContent(
      "Số tiền điền sẵn lấy lại cả bút toán này.",
    );
    expect(await violations(document.body)).toEqual([]);
    type("20000");
    press("Tiếp tục");
    expect(dialog()).toHaveTextContent(
      "Trừ 20.000đ khỏi ví của người bán s-1, sửa bút toán sale:o-1?",
    );
    expect(actions.createAdjustmentAction).not.toHaveBeenCalled();
    expect(await violations(document.body)).toEqual([]);
    press("Xác nhận điều chỉnh");
    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith("Đã ghi điều chỉnh."),
    );
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(actions.createAdjustmentAction.mock.calls).toHaveLength(1);
    expect(actions.createAdjustmentAction.mock.calls[0]).toEqual([
      {
        key: expect.any(String),
        sellerId: "s-1",
        amount: -20000,
        reason: AdjustmentReason.WRONG_BOOKING,
        expectedBalance: 475000,
        batchId: "sale:o-1",
        alsoSettles: [],
      },
      "o-1",
    ]);
  });

  it("corrects an item of the comparison", async () => {
    actions.createAdjustmentAction.mockResolvedValue({
      ok: true,
      message: "Đã ghi điều chỉnh.",
      settledItems: [(item as { item: unknown }).item],
    });
    show(item);
    await confirm("Xác nhận điều chỉnh");
    expect(sent()).toMatchObject({
      sellerId: "s-1",
      amount: -1000,
      item: { rule: ReconciliationRule.UNDO_BATCH, subjectId: "o-1/u-1" },
    });
    expect(sent()).not.toHaveProperty("batchId");
    await waitFor(() =>
      expect(dialog()).toHaveTextContent("Đối soát hằng đêm sẽ không báo lại:"),
    );
    expect(dialog()).toHaveTextContent("Bút toán của khoản hoàn o-1/u-1");
    expect(screen.queryByRole("button", { name: "Tiếp tục" })).toBeNull();
    expect(toast.success).not.toHaveBeenCalled();
    expect(await violations(document.body)).toEqual([]);
  });

  it("names the further items before and after the booking", async () => {
    actions.furtherItemsAction.mockResolvedValue({
      ok: true,
      items: [...others, (item as { item: unknown }).item],
    });
    actions.createAdjustmentAction.mockResolvedValue({
      ok: true,
      message: "Đã ghi điều chỉnh.",
      settledItems: others,
    });
    show(item);
    await waitFor(() => screen.getByLabelText("Ghi có của đơn o-1"));
    expect(screen.getAllByRole("checkbox")).toHaveLength(2);
    for (const box of screen.getAllByRole("checkbox")) {
      expect(box).not.toBeChecked();
      fireEvent.click(box);
    }
    expect(await violations(document.body)).toEqual([]);
    press("Tiếp tục");
    expect(dialog()).toHaveTextContent("Các sai lệch cũng được coi là đã sửa:");
    expect(dialog()).toHaveTextContent("Phần Agora trả của đơn COD o-1");
    press("Xác nhận điều chỉnh");
    await waitFor(() =>
      expect(dialog()).toHaveTextContent("Đối soát hằng đêm sẽ không báo lại:"),
    );
    expect(sent().alsoSettles).toEqual(others);
    expect(actions.furtherItemsAction).toHaveBeenCalledWith("s-1", "o-1");

    actions.createAdjustmentAction.mockClear();
    show(line);
    await waitFor(() => screen.getByLabelText("Ghi có của đơn o-1"));
    await confirm("Xác nhận điều chỉnh");
    expect(sent().alsoSettles).toEqual([]);

    actions.createAdjustmentAction.mockClear();
    actions.furtherItemsAction.mockResolvedValue({ ok: false });
    show(line);
    await waitFor(() =>
      screen.getByText("Chưa tải được các sai lệch khác của đơn này."),
    );
    await confirm("Xác nhận điều chỉnh");
    expect(sent().alsoSettles).toEqual([]);
  });

  it("offers further items only for a target with an order", () => {
    for (const target of [
      { ...line, orderId: "" },
      repaid,
      { ...repaid, kind: "written_off" as const },
      {
        ...item,
        item: { rule: ReconciliationRule.PAYOUT_ENTRY, subjectId: "p-1" },
      } as AdjustmentTarget,
    ]) {
      show(target);
      expect(screen.queryByRole("checkbox")).toBeNull();
    }
    expect(actions.furtherItemsAction).not.toHaveBeenCalled();
  });

  it("books nothing on a second activation of the button to go on", async () => {
    show(repaid);
    const next = button("Tiếp tục");
    next.focus();
    fireEvent.click(next);
    fireEvent.click(document.activeElement as Element);
    expect(actions.createAdjustmentAction).not.toHaveBeenCalled();
    expect(document.activeElement).toHaveTextContent(
      "Người bán s-1 đã chuyển khoản 20.000đ cho Agora?",
    );
    fireEvent.click(button("Xác nhận đã nhận tiền"), { detail: 2 });
    expect(actions.createAdjustmentAction).not.toHaveBeenCalled();
    fireEvent.click(button("Xác nhận đã nhận tiền"), { detail: 1 });
    await waitFor(() =>
      expect(actions.createAdjustmentAction).toHaveBeenCalledTimes(1),
    );
  });

  it("records a repayment and a write-off", async () => {
    show(repaid);
    expect(
      screen.getByRole("dialog", { name: "Ghi nhận trả nợ" }),
    ).toBeTruthy();
    expect(dialog()).toHaveTextContent(
      "Phần nhiều hơn khoản nợ sẽ nằm trong ví của người bán.",
    );
    expect(screen.queryByRole("radio")).toBeNull();
    expect(screen.getAllByRole("textbox")).toEqual([amount()]);
    press("Tiếp tục");
    expect(dialog()).toHaveTextContent(
      "Người bán s-1 đã chuyển khoản 20.000đ cho Agora?",
    );
    expect(dialog()).toHaveTextContent(
      "Người bán đọc được số tiền và lý do. Bút toán không sửa hay xóa được.",
    );
    press("Xác nhận đã nhận tiền");
    await waitFor(() => expect(toast.success).toHaveBeenCalledTimes(1));

    show(repaid);
    type("30000");
    await confirm("Xác nhận đã nhận tiền");
    await waitFor(() => expect(toast.success).toHaveBeenCalledTimes(2));

    show({ ...repaid, debt: 0, balance: 0 });
    expect(amount()).toHaveValue("");
    type("5000");
    await confirm("Xác nhận đã nhận tiền");
    await waitFor(() => expect(toast.success).toHaveBeenCalledTimes(3));

    show({ ...repaid, kind: "written_off" });
    expect(screen.getByRole("dialog", { name: "Xóa nợ" })).toBeTruthy();
    press("Tiếp tục");
    expect(dialog()).toHaveTextContent(
      "Agora xóa 20.000đ trong khoản nợ của người bán s-1?",
    );
    press("Xác nhận xóa nợ");
    await waitFor(() => expect(toast.success).toHaveBeenCalledTimes(4));

    const calls = actions.createAdjustmentAction.mock.calls.map(([input]) => [
      input.reason,
      input.amount,
      input.expectedBalance,
      input.batchId ?? input.item,
    ]);
    expect(calls).toEqual([
      [AdjustmentReason.DEBT_REPAID, 20000, -20000, undefined],
      [AdjustmentReason.DEBT_REPAID, 30000, -20000, undefined],
      [AdjustmentReason.DEBT_REPAID, 5000, 0, undefined],
      [AdjustmentReason.DEBT_WRITTEN_OFF, 20000, -20000, undefined],
    ]);
  });

  it.each(["1.000", "-5", "0", "1,5", ""])("refuses the amount %s", (value) => {
    show(line);
    type(value);
    press("Tiếp tục");
    expect(amount()).toHaveAccessibleDescription(
      "Số tiền là số đồng nguyên, lớn hơn 0.",
    );
    expect(
      screen.queryByRole("button", { name: "Xác nhận điều chỉnh" }),
    ).toBeNull();
  });

  it("refuses 21 further items and a missing direction", async () => {
    actions.furtherItemsAction.mockResolvedValue({
      ok: true,
      items: Array.from({ length: 21 }, (_, i) => ({
        rule: ReconciliationRule.UNDO_BATCH,
        subjectId: `o-1/${i}`,
      })),
    });
    show({ ...line, batchAmount: 0 });
    await waitFor(() => screen.getAllByRole("checkbox"));
    for (const box of screen.getAllByRole("checkbox")) fireEvent.click(box);
    type("5");
    press("Tiếp tục");
    screen.getByText("Chọn tối đa 20 sai lệch.");
    screen.getByText("Vui lòng chọn cộng hay trừ.");
    expect(actions.createAdjustmentAction).not.toHaveBeenCalled();
    expect(await violations(document.body)).toEqual([]);
  });

  it("shows the latest corrections after the balance changed", async () => {
    actions.createAdjustmentAction.mockResolvedValueOnce({
      ok: false,
      balanceChanged: true,
      error: "Số dư ví đã đổi.",
    });
    const { rerender } = render(
      <AdjustmentDesk>
        <AdjustmentButton target={repaid}>Mở</AdjustmentButton>
      </AdjustmentDesk>,
    );
    press("Mở");
    rerender(
      <AdjustmentDesk>
        <AdjustmentButton target={{ ...repaid, debt: 0, balance: 0 }}>
          Mở
        </AdjustmentButton>
      </AdjustmentDesk>,
    );
    await confirm("Xác nhận đã nhận tiền");
    expect(sent().expectedBalance).toBe(-20000);
    await waitFor(() => expect(dialog()).toHaveTextContent("Số dư ví: 0đ"));
    expect(dialog()).toHaveTextContent("Số dư ví đã đổi.");
    expect(dialog()).toHaveTextContent(
      "Các điều chỉnh gần đây của người bán này",
    );
    expect(dialog()).toHaveTextContent(
      "Agora đã nhận tiền chuyển khoản để trả nợ",
    );
    expect(dialog()).toHaveTextContent("Chuyển khoản của người bán");
    expect(dialog()).toHaveTextContent(
      "Nếu khoản chuyển này đã có trong danh sách, hãy đóng biểu mẫu. Hệ thống không nhận ra một khoản được ghi hai lần.",
    );
    expect(amount()).toHaveValue("20000");
    expect(await violations(document.body)).toEqual([]);
    await confirm("Xác nhận đã nhận tiền");
    await waitFor(() => expect(toast.success).toHaveBeenCalled());
    expect(sent(1)).toMatchObject({ amount: 20000, expectedBalance: 0 });

    actions.createAdjustmentAction.mockResolvedValueOnce({
      ok: false,
      balanceChanged: true,
      error: "Số dư ví đã đổi.",
    });
    actions.walletNowAction.mockResolvedValue({ ok: false });
    show(repaid);
    press("Tiếp tục");
    press("Xác nhận đã nhận tiền");
    await waitFor(() =>
      screen.getByText("Chưa tải được số dư ví và các điều chỉnh gần đây."),
    );
    expect(button("Thử lại")).toBeEnabled();
    expect(button("Tiếp tục")).toBeDisabled();
  });

  it("reads the balance when the page shows none", async () => {
    let answer: (value: unknown) => void = () => {};
    actions.walletNowAction.mockReturnValueOnce(
      new Promise((resolve) => {
        answer = resolve;
      }),
    );
    show({ ...item, balance: null });
    expect(button("Tiếp tục")).toBeDisabled();
    answer({ ok: false });
    await waitFor(() => screen.getByRole("button", { name: "Thử lại" }));
    actions.walletNowAction.mockResolvedValue({
      ok: true,
      balance: 7000,
      corrections: [],
    });
    press("Thử lại");
    await waitFor(() => expect(dialog()).toHaveTextContent("Số dư ví: 7.000đ"));
    expect(dialog()).toHaveTextContent("Chưa có điều chỉnh nào.");
    await confirm("Xác nhận điều chỉnh");
    expect(sent().expectedBalance).toBe(7000);
    expect(actions.walletNowAction).toHaveBeenCalledWith("s-1");
  });

  it("repeats the same correction after a lost answer", async () => {
    actions.createAdjustmentAction.mockResolvedValueOnce({
      ok: false,
      unanswered: true,
      error: "Chưa nhận được kết quả.",
    });
    actions.createAdjustmentAction.mockResolvedValueOnce({
      ok: true,
      message: "Điều chỉnh này đã được ghi ở lần gửi trước.",
      settledItems: others,
    });
    show(line);
    await confirm("Xác nhận điều chỉnh");
    await waitFor(() => screen.getByRole("button", { name: "Gửi lại" }));
    expect(screen.queryByLabelText("Số tiền (đồng)")).toBeNull();
    expect(screen.queryByRole("button", { name: "Quay lại" })).toBeNull();
    expect(dialog()).toHaveTextContent("Chưa nhận được kết quả.");
    press("Gửi lại");
    await waitFor(() =>
      expect(dialog()).toHaveTextContent(
        "Điều chỉnh này đã được ghi ở lần gửi trước.",
      ),
    );
    expect(dialog()).toHaveTextContent("Ghi có của đơn o-1");
    expect(sent(1)).toEqual(sent(0));
    fireEvent.click(
      screen.getAllByRole("button", { name: "Đóng" })[0] as HTMLElement,
    );
    press("Mở");
    await confirm("Xác nhận điều chỉnh");
    await waitFor(() =>
      expect(actions.createAdjustmentAction).toHaveBeenCalledTimes(3),
    );
    expect(sent(2).key).not.toBe(sent(0).key);
  });

  it("locks the form when the action throws", async () => {
    actions.createAdjustmentAction.mockRejectedValue(new Error("gone"));
    vi.spyOn(console, "error").mockImplementation(() => {});
    show(line);
    await confirm("Xác nhận điều chỉnh");
    await waitFor(() => screen.getByRole("button", { name: "Gửi lại" }));
    expect(dialog()).toHaveTextContent("Chưa nhận được kết quả.");
    vi.restoreAllMocks();
  });

  it("keeps the values after a refusal", async () => {
    actions.createAdjustmentAction.mockResolvedValueOnce({
      ok: false,
      error: "Không thể xóa nhiều hơn khoản nợ hiện tại.",
    });
    show(line);
    type("20000");
    await confirm("Xác nhận điều chỉnh");
    await waitFor(() =>
      expect(dialog()).toHaveTextContent("Không thể xóa nhiều hơn"),
    );
    expect(amount()).toHaveValue("20000");
    press("Tiếp tục");
    press("Quay lại");
    expect(amount()).toHaveValue("20000");
  });
});
