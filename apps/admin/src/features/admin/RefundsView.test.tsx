import { RefundByHandReason } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { violations } from "@fe-platform/ui/testing/axe";
import { act, fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { ProviderRefundRow } from "@/lib/gateway/providerRefunds";
import {
  ProviderRefundError,
  ProviderRefundStatus,
  UnmatchedMoneyReason,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";

import { RefundsView } from "./RefundsView";
import { refundPaidByHandAction, retryRefundAction } from "./refundActions";

vi.mock("next/navigation", () => ({
  useRouter: () => ({ refresh: vi.fn(), push: vi.fn() }),
}));
vi.mock("./refundActions", () => ({
  retryRefundAction: vi.fn(),
  refundPaidByHandAction: vi.fn(),
}));
const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));

const row = (over: Partial<ProviderRefundRow> = {}): ProviderRefundRow => ({
  id: "r1",
  amount: 5000,
  status: ProviderRefundStatus.FAILED,
  orderId: "order-1",
  unmatchedReason: UnmatchedMoneyReason.UNSPECIFIED,
  providerTxnId: "T1",
  tries: 10,
  lastError: ProviderRefundError.REFUSED,
  paidByHand: false,
  note: "",
  bankReference: "",
  createdAt: "2026-12-01T17:30:00.000Z",
  ...over,
});
const show = (rows: ProviderRefundRow[], extra = {}) =>
  render(
    <RefundsView
      rows={rows}
      nextCursor=""
      filter="failed"
      canDecide
      canPayouts
      {...extra}
    />,
  );
const press = (name: string) =>
  act(async () => {
    fireEvent.click(screen.getByRole("button", { name }));
  });

beforeEach(() => vi.clearAllMocks());

const reason = (code: RefundByHandReason) =>
  fireEvent.change(screen.getByRole("combobox"), {
    target: { value: String(code) },
  });
const note = (value: string) =>
  fireEvent.change(screen.getByLabelText(/^Ghi chú/), { target: { value } });

describe("RefundsView", () => {
  it("draws no decision without refund.decide", () => {
    show([row()], { canDecide: false, canPayouts: false });
    expect(screen.queryAllByRole("button")).toEqual([]);
    expect(screen.queryByRole("link", { name: "Rút tiền" })).toBeNull();
  });

  it("lists failed and unmatched money and offers a decision only on a failed one", async () => {
    const { container } = show([
      row(),
      row({
        id: "r2",
        orderId: "",
        status: ProviderRefundStatus.SUCCEEDED,
        unmatchedReason: UnmatchedMoneyReason.DUPLICATE_PAYMENT,
        lastError: ProviderRefundError.UNSPECIFIED,
      }),
    ]);
    const [, failed, loose] = screen.getAllByRole("row");
    expect(failed).toHaveTextContent("5.000đ");
    expect(failed).toHaveTextContent("Hoàn tiền của đơn hàng");
    expect(failed).toHaveTextContent("10 lần thử, cổng thanh toán từ chối");
    expect(loose).toHaveTextContent("Người mua trả tiền hai lần");
    expect(loose).toHaveTextContent("Đã hoàn");
    expect(screen.getAllByRole("button", { name: "Gửi lại" })).toHaveLength(1);
    expect(await violations(container)).toEqual([]);
  });

  it("writes the reason of a failed try in words", () => {
    show([
      row({ id: "a", tries: 3, lastError: ProviderRefundError.NO_ANSWER }),
      row({ id: "b", tries: 4, lastError: ProviderRefundError.NO_PROVIDER }),
      row({ id: "c", tries: 10, lastError: ProviderRefundError.REFUSED }),
    ]);
    for (const text of [
      "3 lần thử, cổng thanh toán không trả lời",
      "4 lần thử, cổng thanh toán không còn được cấu hình",
      "10 lần thử, cổng thanh toán từ chối",
    ]) {
      expect(screen.getByText(text)).toBeInTheDocument();
    }
    expect(document.body.textContent).not.toMatch(/REFUSED|NO_ANSWER|PROVIDER/);
  });

  it("shows an unknown reason and status of a refund as unknown", () => {
    show([
      row({
        unmatchedReason: 99 as UnmatchedMoneyReason,
        status: 99 as ProviderRefundStatus,
      }),
    ]);
    expect(screen.getAllByText("Không xác định")).toHaveLength(2);
  });

  it("links the tabs, the filters and the next page", () => {
    show([row()], { nextCursor: "c1" });
    const href = (name: string) =>
      screen.getByRole("link", { name }).getAttribute("href");
    expect(href("Rút tiền")).toBe("/admin/payouts");
    expect(href("Tiền không khớp đơn")).toBe(
      "/admin/payouts/refunds?filter=unmatched",
    );
    expect(href("Trang sau")).toBe(
      "/admin/payouts/refunds?filter=failed&cursor=c1&page=2",
    );
  });

  it("sends a refund again", async () => {
    vi.mocked(retryRefundAction).mockResolvedValue({ ok: true, message: "Đã" });
    show([row()]);
    await press("Gửi lại");
    await press("Xác nhận gửi lại");
    expect(retryRefundAction).toHaveBeenCalledWith("r1");
    expect(toast.success).toHaveBeenCalledWith("Đã");
  });

  it("needs a note to record a payment by hand", async () => {
    vi.mocked(refundPaidByHandAction).mockResolvedValue({
      ok: true,
      message: "Đã ghi",
    });
    show([row()]);
    await press("Đã trả thủ công");
    expect(screen.getByRole("dialog")).toHaveTextContent(
      /Chỉ xác nhận sau khi đã chuyển [\d.]+đ cho người mua\./,
    );
    fireEvent.change(screen.getByLabelText(/Mã giao dịch ngân hàng/), {
      target: { value: "FT1" },
    });
    await press("Xác nhận đã trả tiền");
    expect(refundPaidByHandAction).not.toHaveBeenCalled();
    reason(RefundByHandReason.OTHER);
    await press("Xác nhận đã trả tiền");
    expect(refundPaidByHandAction).not.toHaveBeenCalled();
    note("CK 123");
    await press("Xác nhận đã trả tiền");
    expect(refundPaidByHandAction).toHaveBeenCalledWith(
      "r1",
      RefundByHandReason.OTHER,
      "CK 123",
      "FT1",
    );
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("asks for the bank reference of a refund paid by hand", async () => {
    vi.mocked(refundPaidByHandAction).mockResolvedValue({
      ok: true,
      message: "Đã ghi",
    });
    const { baseElement } = show([row()]);
    await press("Đã trả thủ công");
    reason(RefundByHandReason.OTHER);
    note("CK 123");
    await press("Xác nhận đã trả tiền");
    expect(refundPaidByHandAction).not.toHaveBeenCalled();
    expect(screen.getByLabelText(/Mã giao dịch ngân hàng/)).toBeInvalid();
    expect(await violations(baseElement)).toEqual([]);
    fireEvent.change(screen.getByLabelText(/Mã giao dịch ngân hàng/), {
      target: { value: "FT123" },
    });
    await press("Xác nhận đã trả tiền");
    expect(refundPaidByHandAction).toHaveBeenCalledWith(
      "r1",
      RefundByHandReason.OTHER,
      "CK 123",
      "FT123",
    );
  });

  it("lists the bank reference of a refund paid by hand", () => {
    show([
      row({
        status: ProviderRefundStatus.SUCCEEDED,
        paidByHand: true,
        bankReference: "FT123",
      }),
    ]);
    expect(screen.getAllByRole("row")[1]).toHaveTextContent(
      "Mã giao dịch ngân hàng: FT123",
    );
  });

  it("keeps the dialog open with the error when nothing changed", async () => {
    vi.mocked(refundPaidByHandAction).mockResolvedValue({
      ok: false,
      error: "Gián đoạn",
    });
    show([row()]);
    await press("Đã trả thủ công");
    reason(RefundByHandReason.ACCOUNT_CLOSED);
    fireEvent.change(screen.getByLabelText(/Mã giao dịch ngân hàng/), {
      target: { value: "FT1" },
    });
    await press("Xác nhận đã trả tiền");
    expect(screen.getByRole("dialog")).toHaveTextContent("Gián đoạn");
  });
});
