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

import { PayoutsView } from "./PayoutsView";
import { payoutRow as row } from "./testing/payoutRow";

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

beforeEach(() => vi.clearAllMocks());
afterEach(cleanup);

const show = (rows: PayoutRow[], extra = {}) =>
  render(
    <PayoutsView
      rows={rows}
      nextCursor=""
      status="PENDING"
      linkUsers
      linkWallets
      canDecide
      canRefunds
      now={Date.parse("2026-12-03T00:00:00.000Z")}
      {...extra}
    />,
  );

const button = (name: string) => screen.getByRole("button", { name });
const press = (name: string) => fireEvent.click(button(name));

describe("PayoutsView permissions", () => {
  it("draws no decision without payout.decide", () => {
    show([row()], { canDecide: false });
    expect(screen.queryAllByRole("button").map((b) => b.textContent)).toEqual([
      "Tìm",
    ]);
    expect(screen.queryByRole("columnheader", { name: "Thao tác" })).toBeNull();
  });

  it("links the seller to the wallet only with wallet.view", () => {
    show([row()]);
    expect(screen.getByRole("link", { name: "seller-1" })).toHaveAttribute(
      "href",
      "/admin/wallets?seller=seller-1",
    );
    cleanup();
    show([row()], { linkWallets: false });
    expect(screen.queryByRole("link", { name: "seller-1" })).toBeNull();
  });

  it("shows the refunds tab only with refund.view", () => {
    show([row()], { canRefunds: false });
    expect(screen.getByRole("link", { name: "Rút tiền" })).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Hoàn tiền" })).toBeNull();
  });
});

describe("PayoutsView list", () => {
  it("lists the payouts in the given order with a masked account number", () => {
    const { container } = show([
      row(),
      row({
        id: "p2",
        sellerId: "seller-2",
        accountName: "TRAN THI B",
        sellerBalance: -50000,
      }),
    ]);
    const [, first, second] = screen.getAllByRole("row");
    for (const text of [
      "seller-1",
      "100.000đ",
      "Vietcombank",
      "NGUYEN VAN A",
      "******6789",
      "2026-12-02 00:30",
      "375.000đ",
    ]) {
      expect(within(first).getByText(text)).toBeInTheDocument();
    }
    expect(within(second).getByText("TRAN THI B")).toBeInTheDocument();
    expect(within(second).getByText("-50.000đ")).toBeInTheDocument();
    expect(container.innerHTML).not.toContain("0123456789");
  });

  it("names the bank in the list and in the transfer dialog", () => {
    show([row({ bankCode: "CTG" }), row({ id: "p2", bankCode: "vietcom" })]);
    const [, known, unknown] = screen.getAllByRole("row");
    expect(known).toHaveTextContent("VietinBank");
    expect(unknown).toHaveTextContent("Ngân hàng không xác định (vietcom)");
    fireEvent.click(
      within(known as HTMLElement).getByRole("button", { name: "Duyệt" }),
    );
    expect(screen.getByRole("dialog")).toHaveTextContent("VietinBank");
  });

  it("filters by view and links the next page without bank details", () => {
    show([row()], { nextCursor: "c1" });
    const filter = screen.getByRole("navigation", {
      name: "Lọc yêu cầu rút tiền",
    });
    const links = within(filter).getAllByRole("link");
    expect(links.map((a) => a.getAttribute("href"))).toEqual(
      [
        "pending",
        "processing",
        "completed",
        "failed",
        "rejected",
        "unclaimed",
      ].map((v) => `/admin/payouts?status=${v}`),
    );
    expect(links.map((a) => a.getAttribute("aria-current"))).toEqual([
      "true",
      null,
      null,
      null,
      null,
      null,
    ]);
    expect(screen.getByRole("link", { name: "Trang sau" })).toHaveAttribute(
      "href",
      "/admin/payouts?status=pending&cursor=c1&page=2",
    );
  });

  it("shows the empty text and no next page", () => {
    show([]);
    expect(
      screen.getByText("Không có yêu cầu rút tiền nào."),
    ).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Trang sau" })).toBeNull();
  });

  it("offers no action on a rejected payout and names its reason", () => {
    show(
      [
        row({
          status: "REJECTED",
          rejectReason: PayoutRejectReason.ON_REQUEST,
        }),
      ],
      { status: "REJECTED" },
    );
    expect(screen.queryByRole("button", { name: "Duyệt" })).toBeNull();
    expect(screen.queryByRole("columnheader", { name: "Thao tác" })).toBeNull();
    expect(screen.getByText("bạn đã đề nghị hủy")).toBeInTheDocument();
    expect(
      screen.queryByRole("columnheader", { name: "Số dư người bán" }),
    ).toBeNull();
  });

  it("shows code, day and reason of a failed transfer", () => {
    show(
      [
        row({
          status: "FAILED",
          failure: PayoutFailure.NAME_MISMATCH,
          transferCode: "AGR0TEST0TEST01",
          paidAt: "",
        }),
      ],
      { status: "FAILED" },
    );
    const [, cells] = screen.getAllByRole("row");
    expect(cells).toHaveTextContent("AGR0TEST0TEST01");
    expect(cells).toHaveTextContent("tên chủ tài khoản không khớp");
    expect(
      screen.getByRole("columnheader", { name: "Ngày chuyển" }),
    ).toBeInTheDocument();
  });

  it("masks the account number in every view", () => {
    for (const status of ["PENDING", "PROCESSING", "COMPLETED"] as const) {
      const { container } = show(
        [
          row({
            status,
            accountNumber: status === "COMPLETED" ? "******6789" : "0123456789",
          }),
          row({ id: "p2", status, accountErased: true, accountNumber: "" }),
        ],
        { status },
      );
      expect(screen.getByText("******6789")).toBeInTheDocument();
      expect(screen.getAllByText("Đã xóa")).toHaveLength(2);
      expect(container.innerHTML).not.toContain("0123456789");
      cleanup();
    }
  });

  it("marks a wallet below zero before the transfer", () => {
    show(
      [
        row({ status: "PROCESSING", sellerBalance: -200000, moneyShort: true }),
        row({ id: "p2", status: "PROCESSING", sellerBalance: 0 }),
      ],
      { status: "PROCESSING" },
    );
    const [, first, second] = screen.getAllByRole("row");
    expect(first).toHaveTextContent("-200.000đ");
    expect(first).toHaveTextContent("Ví đang âm");
    expect(first).not.toHaveTextContent("Tiền đang bị giữ");
    expect(second).not.toHaveTextContent("Ví đang âm");
  });

  it("marks money that is held since the approval", () => {
    show(
      [
        row({ status: "PROCESSING", sellerBalance: 69517, moneyShort: true }),
        row({ id: "p2", status: "PROCESSING", sellerBalance: 69517 }),
      ],
      { status: "PROCESSING" },
    );
    const [, first, second] = screen.getAllByRole("row");
    expect(first).toHaveTextContent("Tiền đang bị giữ");
    expect(second).not.toHaveTextContent("Tiền đang bị giữ");
  });

  it("shows the age of the approval", () => {
    show(
      [row({ status: "PROCESSING", approvedAt: "2026-12-02T00:00:00.000Z" })],
      { status: "PROCESSING" },
    );
    expect(screen.getByText("2026-12-02 07:00 (1 ngày)")).toBeInTheDocument();
  });

  it("says that unclaimed money stays with Agora", () => {
    show([row({ status: "FAILED", unclaimed: true, accountErased: true })], {
      status: "UNCLAIMED",
    });
    expect(
      screen.getByText(/Tiền nằm ở Agora và chưa chi được/),
    ).toBeInTheDocument();
    expect(screen.queryByRole("columnheader", { name: "Thao tác" })).toBeNull();
  });

  it("disables the approval with its explanation", () => {
    show([row({ canApprove: false })]);
    expect(button("Duyệt")).toBeDisabled();
    expect(button("Duyệt")).toHaveAccessibleDescription(
      "Số dư có thể rút không đủ (tiền đã hoàn hoặc đang bị giữ). Hãy xem ví người bán trước khi từ chối.",
    );
    expect(screen.getByRole("link", { name: "ví người bán" })).toHaveAttribute(
      "href",
      "/admin/wallets?seller=seller-1",
    );
    expect(button("Từ chối")).toBeEnabled();
    cleanup();
    show([row({ canApprove: false, accountErased: true })]);
    expect(button("Duyệt")).toHaveAccessibleDescription(
      "Tài khoản nhận tiền đã bị xóa, chỉ có thể từ chối.",
    );
    expect(button("Từ chối")).toBeEnabled();
  });
});

describe("PayoutsView approve", () => {
  const approve = () => actions.approvePayoutAction;

  it("shows the full account number and approves once", async () => {
    approve().mockResolvedValue({
      ok: true,
      message: "Đã duyệt yêu cầu rút tiền.",
    });
    show([row()]);
    press("Duyệt");
    const dialog = screen.getByRole("dialog");
    expect(within(dialog).getByText("0123456789")).toBeInTheDocument();
    expect(approve()).not.toHaveBeenCalled();
    press("Xác nhận duyệt");
    press("Xác nhận duyệt");
    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith("Đã duyệt yêu cầu rút tiền."),
    );
    expect(approve().mock.calls).toEqual([["p1"]]);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("cancels without a call", () => {
    show([row()]);
    press("Duyệt");
    press("Hủy");
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(approve()).not.toHaveBeenCalled();
  });

  it("closes the dialog and says that the payout was handled elsewhere", async () => {
    approve().mockResolvedValue({
      ok: false,
      handled: true,
      error: "Yêu cầu rút tiền này đã được xử lý.",
    });
    show([row()]);
    press("Duyệt");
    press("Xác nhận duyệt");
    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledWith(
        "Yêu cầu rút tiền này đã được xử lý.",
      ),
    );
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("keeps the dialog open with the error when the resolve is unavailable", async () => {
    approve().mockResolvedValue({ ok: false, error: "Đang gián đoạn." });
    show([row()]);
    press("Duyệt");
    press("Xác nhận duyệt");
    const dialog = screen.getByRole("dialog");
    expect(
      await within(dialog).findByText("Đang gián đoạn."),
    ).toBeInTheDocument();
    expect(button("Xác nhận duyệt")).toBeEnabled();
    expect(toast.success).not.toHaveBeenCalled();
  });
});

describe("PayoutsView accessibility", () => {
  it.each(["Duyệt", "Từ chối"])(
    "the queue and the dialog of %s have no axe violations",
    async (action) => {
      show([row()], { nextCursor: "c1" });
      expect(await violations(document.body)).toEqual([]);
      press(action);
      expect(await screen.findByRole("dialog")).toBeInTheDocument();
      expect(await violations(document.body)).toEqual([]);
    },
  );
});
