import { violations } from "@fe-platform/ui/testing/axe";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { PayoutRow } from "@/lib/gateway/payouts";
import {
  PayoutFailure,
  PayoutRejectReason,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";

import { PayoutRowControls } from "./PayoutRowControls";
import { payoutRow } from "./testing/payoutRow";

const actions = vi.hoisted(() => ({
  approvePayoutAction: vi.fn(),
  payPayoutAction: vi.fn(),
  failPayoutAction: vi.fn(),
  rejectPayoutAction: vi.fn(),
  findPayoutAction: vi.fn(),
}));
vi.mock("./payoutActions", () => actions);
const router = vi.hoisted(() => ({ refresh: vi.fn() }));
vi.mock("next/navigation", () => ({ useRouter: () => router }));
const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));

const CODE = "AGR0TEST0TEST01";
const NOT_SENT = /Agora đã dừng lệnh trước khi chuyển/;
const processing = (over: Partial<PayoutRow> = {}) =>
  payoutRow({ status: "PROCESSING", transferCode: CODE, ...over });
const completed = (over: Partial<PayoutRow> = {}) =>
  payoutRow({
    status: "COMPLETED",
    transferCode: CODE,
    paidAt: "2026-12-02T02:00:00.000Z",
    ...over,
  });

const show = (payout: PayoutRow, onDone?: () => void) =>
  render(<PayoutRowControls payout={payout} linkWallets onDone={onDone} />);
const button = (name: string) => screen.getByRole("button", { name });
const press = (name: string) => fireEvent.click(button(name));
const names = () => screen.queryAllByRole("button").map((b) => b.textContent);
const dialog = () => screen.getByRole("dialog");

beforeEach(() => {
  vi.clearAllMocks();
  for (const action of Object.values(actions)) {
    action.mockResolvedValue({ ok: true, message: "xong" });
  }
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("PayoutRowControls", () => {
  it("offers the steps of each state", () => {
    const steps = {
      PENDING: ["Duyệt", "Từ chối"],
      PROCESSING: ["Đã chuyển tiền", "Chuyển không thành công"],
      COMPLETED: ["Ngân hàng trả lại tiền"],
      FAILED: [],
      REJECTED: [],
      UNSPECIFIED: [],
    } as const;
    for (const [status, want] of Object.entries(steps)) {
      show(payoutRow({ status: status as PayoutRow["status"] }));
      expect(names()).toEqual(want);
      cleanup();
    }
  });

  it("shows the full number only to approve and to pay", () => {
    for (const [payout, name, full] of [
      [payoutRow(), "Duyệt", true],
      [payoutRow(), "Từ chối", false],
      [processing(), "Đã chuyển tiền", true],
      [processing(), "Chuyển không thành công", false],
      [completed(), "Ngân hàng trả lại tiền", false],
    ] as const) {
      show(payout);
      press(name);
      expect(dialog().textContent?.includes("0123456789")).toBe(full);
      cleanup();
    }
  });

  it("sends the release only for a banned seller", async () => {
    show(payoutRow());
    press("Duyệt");
    expect(screen.queryByText(/đã bị khoá/)).toBeNull();
    press("Xác nhận duyệt");
    await waitFor(() =>
      expect(actions.approvePayoutAction).toHaveBeenCalledTimes(1),
    );
    cleanup();

    show(payoutRow({ id: "p2", sellerBanned: true }));
    press("Duyệt");
    screen.getByText(/Tài khoản người bán đã bị khoá/);
    expect(screen.queryByRole("button", { name: "Xác nhận duyệt" })).toBeNull();
    press("Giải ngân cho người bị khoá");
    await waitFor(() =>
      expect(actions.approvePayoutAction).toHaveBeenCalledTimes(2),
    );
    cleanup();

    show(processing({ id: "p3", sellerBanned: true }));
    press("Đã chuyển tiền");
    press("Xác nhận đã chuyển tiền");
    await waitFor(() =>
      expect(actions.payPayoutAction).toHaveBeenCalledTimes(1),
    );
    expect(actions.approvePayoutAction.mock.calls).toEqual([
      ["p1"],
      ["p2", true],
    ]);
    expect(actions.payPayoutAction.mock.calls).toEqual([["p3"]]);
  });

  it("gives the transfer code and confirms with one button", async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    vi.stubGlobal("navigator", { clipboard: { writeText } });
    show(processing());
    press("Đã chuyển tiền");
    expect(screen.getByText(CODE)).toBeInTheDocument();
    expect(screen.queryByRole("textbox")).toBeNull();
    expect(screen.queryByRole("radio")).toBeNull();
    press("Sao chép");
    await waitFor(() => screen.getByText("Đã sao chép"));
    expect(writeText).toHaveBeenCalledWith(CODE);
    expect(await violations(document.body)).toEqual([]);
    press("Xác nhận đã chuyển tiền");
    await waitFor(() => expect(toast.success).toHaveBeenCalledWith("xong"));
    expect(actions.payPayoutAction.mock.calls).toEqual([["p1"]]);
    expect(screen.queryByRole("dialog")).toBeNull();
    cleanup();

    writeText.mockRejectedValue(new Error("denied"));
    show(processing());
    press("Đã chuyển tiền");
    press("Sao chép");
    await waitFor(() =>
      screen.getByText("Chưa sao chép được. Hãy chọn mã và sao chép."),
    );
  });

  it("needs a reason from the list", async () => {
    show(payoutRow());
    press("Từ chối");
    expect(
      screen.getAllByRole("radio").map((r) => r.closest("div")?.textContent),
    ).toEqual([
      "thông tin tài khoản nhận tiền chưa đúng",
      "số dư có thể rút không đủ, vì tiền đã hoàn hoặc đang bị giữ",
      "Agora đang kiểm tra gian hàng của bạn",
      "bạn đã đề nghị hủy",
      "lý do khác, hãy liên hệ Agora",
    ]);
    expect(screen.queryByRole("radio", { checked: true })).toBeNull();
    press("Xác nhận từ chối");
    screen.getByText("Vui lòng chọn lý do.");
    expect(actions.rejectPayoutAction).not.toHaveBeenCalled();
    expect(await violations(document.body)).toEqual([]);
    fireEvent.click(screen.getByLabelText("bạn đã đề nghị hủy"));
    press("Xác nhận từ chối");
    await waitFor(() =>
      expect(actions.rejectPayoutAction).toHaveBeenCalledWith(
        "p1",
        PayoutRejectReason.ON_REQUEST,
      ),
    );
    cleanup();

    show(processing());
    press("Chuyển không thành công");
    expect(screen.getAllByRole("radio")).toHaveLength(5);
    expect(screen.queryByRole("radio", { checked: true })).toBeNull();
    expect(screen.queryByText(/ngân hàng trả lại/)).toBeNull();
    press("Xác nhận không thành công");
    screen.getByText("Vui lòng chọn lý do.");
    expect(actions.failPayoutAction).not.toHaveBeenCalled();
    expect(await violations(document.body)).toEqual([]);
    fireEvent.click(screen.getByLabelText("tài khoản nhận tiền đã đóng"));
    press("Xác nhận không thành công");
    await waitFor(() =>
      expect(actions.failPayoutAction).toHaveBeenCalledWith(
        "p1",
        PayoutFailure.ACCOUNT_CLOSED,
      ),
    );
  });

  it("records that the bank returned the money", async () => {
    show(completed());
    press("Ngân hàng trả lại tiền");
    expect(dialog()).toHaveTextContent(CODE);
    expect(dialog()).toHaveTextContent("2026-12-02 09:00");
    expect(await violations(document.body)).toEqual([]);
    press("Xác nhận tiền đã trở lại");
    await waitFor(() =>
      expect(actions.failPayoutAction).toHaveBeenCalledWith(
        "p1",
        PayoutFailure.RETURNED_BY_BANK,
      ),
    );
  });

  it("warns about a ban before a transfer is recorded", () => {
    show(processing({ sellerBanned: true }));
    press("Đã chuyển tiền");
    expect(dialog()).toHaveTextContent(
      "Tài khoản người bán đang bị khoá. Nếu chưa chuyển tiền và không muốn chuyển nữa, hãy chọn Chuyển không thành công.",
    );
    expect(button("Xác nhận đã chuyển tiền")).toBeEnabled();
  });

  it("warns about a wallet below zero before a transfer is recorded", () => {
    show(processing({ sellerBalance: -200000, moneyShort: true }));
    press("Đã chuyển tiền");
    expect(dialog()).toHaveTextContent("Ví của người bán đang âm 200.000đ.");
    expect(dialog()).toHaveTextContent(NOT_SENT);
    expect(dialog()).not.toHaveTextContent("đang bị giữ");
    expect(button("Xác nhận đã chuyển tiền")).toBeEnabled();
    cleanup();
    show(processing({ sellerBalance: 0 }));
    press("Đã chuyển tiền");
    expect(dialog()).not.toHaveTextContent("đang âm");
  });

  it("warns about held money before a transfer is recorded", () => {
    show(processing({ sellerBalance: 69517, moneyShort: true }));
    press("Đã chuyển tiền");
    expect(dialog()).toHaveTextContent(
      "Số dư còn lại của người bán ít hơn số tiền đang bị giữ",
    );
    expect(dialog()).toHaveTextContent(NOT_SENT);
    expect(button("Xác nhận đã chuyển tiền")).toBeEnabled();
    cleanup();
    show(processing({ sellerBalance: 69517 }));
    press("Đã chuyển tiền");
    expect(dialog()).not.toHaveTextContent("đang bị giữ");
  });

  it("says where the money of an erased seller goes", () => {
    for (const [payout, name] of [
      [payoutRow(), "Từ chối"],
      [processing(), "Chuyển không thành công"],
      [completed(), "Ngân hàng trả lại tiền"],
    ] as const) {
      show({ ...payout, accountErased: true });
      press(name);
      expect(dialog()).toHaveTextContent(
        "Người bán đã xóa tài khoản, nên số tiền về Agora và nằm ở mục Tiền trả về không có chủ.",
      );
      cleanup();
      show(payout);
      press(name);
      expect(dialog()).toHaveTextContent(
        "Số tiền trở lại ví của người bán. Người bán đọc được lý do này.",
      );
      cleanup();
    }
  });

  it("writes the words of an erased account in the dialog to pay", () => {
    show(
      processing({ accountErased: true, accountNumber: "", accountName: "" }),
    );
    press("Đã chuyển tiền");
    expect(within(dialog()).getAllByText("Đã xóa")).toHaveLength(2);
    expect(dialog()).toHaveTextContent(
      "Tài khoản nhận tiền đã bị xóa. Nếu chưa chuyển tiền, hãy chọn Chuyển không thành công.",
    );
  });

  it("tells the search after a short balance when the dialog closes", async () => {
    actions.approvePayoutAction.mockResolvedValue({
      ok: false,
      reread: true,
      error: "Số dư có thể rút không đủ.",
    });
    const onDone = vi.fn();
    show(payoutRow(), onDone);
    press("Duyệt");
    press("Xác nhận duyệt");
    await waitFor(() => screen.getByText("Số dư có thể rút không đủ."));
    expect(onDone).not.toHaveBeenCalled();
    press("Huỷ");
    expect(onDone).toHaveBeenCalledTimes(1);
    expect(router.refresh).not.toHaveBeenCalled();
    press("Duyệt");
    press("Huỷ");
    expect(onDone).toHaveBeenCalledTimes(1);
  });

  it("keeps the dialog when the money is already back", async () => {
    actions.payPayoutAction.mockResolvedValue({
      ok: false,
      stale: true,
      error: "Khoản này đã được ghi là không thành công.",
    });
    const onDone = vi.fn();
    show(processing(), onDone);
    press("Đã chuyển tiền");
    press("Xác nhận đã chuyển tiền");
    await waitFor(() =>
      screen.getByText("Khoản này đã được ghi là không thành công."),
    );
    expect(dialog()).toHaveTextContent(CODE);
    expect(button("Xác nhận đã chuyển tiền")).toBeDisabled();
    expect(router.refresh).not.toHaveBeenCalled();
    press("Huỷ");
    expect(router.refresh).toHaveBeenCalledTimes(1);
    expect(onDone).toHaveBeenCalledTimes(1);
  });

  it("keeps the values when the own payout is refused", async () => {
    actions.rejectPayoutAction.mockResolvedValue({
      ok: false,
      error: "Không ai được tự xử lý.",
    });
    show(payoutRow());
    press("Từ chối");
    fireEvent.click(screen.getByLabelText("bạn đã đề nghị hủy"));
    press("Xác nhận từ chối");
    await waitFor(() => screen.getByText("Không ai được tự xử lý."));
    expect(screen.getByLabelText("bạn đã đề nghị hủy")).toBeChecked();
    expect(toast.success).not.toHaveBeenCalled();
    expect(router.refresh).not.toHaveBeenCalled();
  });

  it("repeats the same call after a lost answer", async () => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    actions.payPayoutAction.mockRejectedValueOnce(new Error("lost"));
    show(processing());
    press("Đã chuyển tiền");
    press("Xác nhận đã chuyển tiền");
    await waitFor(() => screen.getByText(/Chưa nhận được kết quả/));
    expect(router.refresh).not.toHaveBeenCalled();
    press("Xác nhận đã chuyển tiền");
    await waitFor(() => expect(toast.success).toHaveBeenCalled());
    expect(actions.payPayoutAction.mock.calls).toEqual([["p1"], ["p1"]]);
  });

  it("tells the search after a decision", async () => {
    const onDone = vi.fn();
    show(completed(), onDone);
    press("Ngân hàng trả lại tiền");
    press("Xác nhận tiền đã trở lại");
    await waitFor(() => expect(onDone).toHaveBeenCalledTimes(1));
  });
});
