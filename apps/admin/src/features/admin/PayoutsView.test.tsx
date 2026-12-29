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

import { PayoutsView } from "./PayoutsView";
import { completePayoutAction, rejectPayoutAction } from "./payoutActions";

vi.mock("./payoutActions", () => ({
  completePayoutAction: vi.fn(),
  rejectPayoutAction: vi.fn(),
}));
const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));

beforeEach(() => vi.clearAllMocks());
afterEach(cleanup);

const row = (over: Partial<PayoutRow> = {}): PayoutRow => ({
  id: "p1",
  sellerId: "seller-1",
  amount: 100000,
  bankCode: "VCB",
  accountNumber: "0123456789",
  accountName: "NGUYEN VAN A",
  createdAt: "2026-12-01T17:30:00.000Z",
  sellerBalance: 375000,
  canComplete: true,
  xuIncome: 0,
  xuSharePercent: 0,
  needsReview: false,
  ...over,
});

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
      {...extra}
    />,
  );

const button = (name: string) => screen.getByRole("button", { name });
const press = (name: string) => fireEvent.click(button(name));

describe("PayoutsView permissions", () => {
  it("draws no decision without payout.decide", () => {
    show([row()], { canDecide: false });
    expect(screen.queryAllByRole("button")).toEqual([]);
    expect(
      screen.queryByRole("columnheader", { name: "Thao tác" }),
    ).toBeNull();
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
      "₫100.000",
      "Vietcombank",
      "NGUYEN VAN A",
      "******6789",
      "2026-12-02 00:30",
      "₫375.000",
    ]) {
      expect(within(first).getByText(text)).toBeInTheDocument();
    }
    expect(within(second).getByText("TRAN THI B")).toBeInTheDocument();
    expect(within(second).getByText("-₫50.000")).toBeInTheDocument();
    expect(container.innerHTML).not.toContain("0123456789");
  });

  it("names the bank in the list and in the transfer dialog", () => {
    show([row({ bankCode: "CTG" }), row({ id: "p2", bankCode: "vietcom" })]);
    const [, known, unknown] = screen.getAllByRole("row");
    expect(known).toHaveTextContent("VietinBank");
    expect(unknown).toHaveTextContent("Ngân hàng không xác định (vietcom)");
    fireEvent.click(
      within(known as HTMLElement).getByRole("button", { name: /Hoàn tất/ }),
    );
    expect(screen.getByRole("dialog")).toHaveTextContent("VietinBank");
  });

  it("filters by status and links the next page without bank details", () => {
    show([row()], { nextCursor: "c1" });
    const filter = screen.getByRole("navigation", {
      name: "Lọc yêu cầu rút tiền",
    });
    const links = within(filter).getAllByRole("link");
    expect(links.map((a) => a.getAttribute("href"))).toEqual([
      "/admin/payouts?status=pending",
      "/admin/payouts?status=completed",
      "/admin/payouts?status=rejected",
    ]);
    expect(links.map((a) => a.getAttribute("aria-current"))).toEqual([
      "true",
      null,
      null,
    ]);
    expect(screen.getByRole("link", { name: "Trang sau" })).toHaveAttribute(
      "href",
      "/admin/payouts?status=pending&cursor=c1",
    );
  });

  it("shows the empty text and no next page", () => {
    show([]);
    expect(
      screen.getByText("Không có yêu cầu rút tiền nào."),
    ).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Trang sau" })).toBeNull();
  });

  it("offers no action on a resolved payout", () => {
    show([row({ accountNumber: "******6789", canComplete: false })], {
      status: "COMPLETED",
    });
    expect(screen.queryAllByRole("button")).toEqual([]);
  });

  it.each(["COMPLETED", "REJECTED"])(
    "shows the account number of a %s payout as the server sent it",
    (status) => {
      show(
        [
          row({ accountNumber: "******6789", canComplete: false }),
          row({ id: "p2", accountNumber: "Đã xóa", canComplete: false }),
        ],
        { status },
      );
      expect(screen.getByText("******6789")).toBeInTheDocument();
      expect(screen.getByText("Đã xóa")).toBeInTheDocument();
    },
  );

  it("disables complete with an explanation when the balance is short", () => {
    show([row({ canComplete: false })]);
    expect(button("Hoàn tất")).toBeDisabled();
    expect(button("Hoàn tất")).toHaveAccessibleDescription(
      "Số dư người bán không đủ, chỉ có thể từ chối.",
    );
    expect(button("Từ chối")).toBeEnabled();
  });
});

describe("PayoutsView complete", () => {
  it("shows the full account number and completes once", async () => {
    vi.mocked(completePayoutAction).mockResolvedValue({
      ok: true,
      message: "Đã hoàn tất yêu cầu rút tiền.",
    });
    show([row()]);
    press("Hoàn tất");
    const dialog = screen.getByRole("dialog");
    expect(within(dialog).getByText("0123456789")).toBeInTheDocument();
    expect(completePayoutAction).not.toHaveBeenCalled();
    press("Xác nhận đã chuyển tiền");
    press("Xác nhận đã chuyển tiền");
    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith(
        "Đã hoàn tất yêu cầu rút tiền.",
      ),
    );
    expect(completePayoutAction).toHaveBeenCalledTimes(1);
    expect(completePayoutAction).toHaveBeenCalledWith("p1");
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("cancels without a call", () => {
    show([row()]);
    press("Hoàn tất");
    press("Huỷ");
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(completePayoutAction).not.toHaveBeenCalled();
  });

  it("closes the dialog and says that the payout was handled elsewhere", async () => {
    vi.mocked(completePayoutAction).mockResolvedValue({
      ok: false,
      handled: true,
      error: "Yêu cầu rút tiền này đã được xử lý.",
    });
    show([row()]);
    press("Hoàn tất");
    press("Xác nhận đã chuyển tiền");
    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledWith(
        "Yêu cầu rút tiền này đã được xử lý.",
      ),
    );
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("keeps the dialog open with the error when the resolve is unavailable", async () => {
    vi.mocked(completePayoutAction).mockResolvedValue({
      ok: false,
      error: "Đang gián đoạn.",
    });
    show([row()]);
    press("Hoàn tất");
    press("Xác nhận đã chuyển tiền");
    const dialog = screen.getByRole("dialog");
    expect(
      await within(dialog).findByText("Đang gián đoạn."),
    ).toBeInTheDocument();
    expect(button("Xác nhận đã chuyển tiền")).toBeEnabled();
    expect(toast.success).not.toHaveBeenCalled();
  });
});

describe("PayoutsView reject", () => {
  it("does not reject without a reason", () => {
    show([row()]);
    press("Từ chối");
    press("Xác nhận từ chối");
    expect(
      screen.getByText("Vui lòng nhập lý do từ chối."),
    ).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText("Lý do từ chối"), {
      target: { value: "   " },
    });
    press("Xác nhận từ chối");
    expect(rejectPayoutAction).not.toHaveBeenCalled();
  });

  it("rejects with the reason", async () => {
    vi.mocked(rejectPayoutAction).mockResolvedValue({
      ok: true,
      message: "Đã từ chối yêu cầu rút tiền.",
    });
    show([row({ canComplete: false })]);
    press("Từ chối");
    const reason = screen.getByLabelText("Lý do từ chối");
    expect(reason).toHaveAttribute("maxlength", "200");
    fireEvent.change(reason, { target: { value: "Sai số tài khoản" } });
    press("Xác nhận từ chối");
    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith(
        "Đã từ chối yêu cầu rút tiền.",
      ),
    );
    expect(rejectPayoutAction).toHaveBeenCalledWith("p1", "Sai số tài khoản");
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});

describe("PayoutsView accessibility", () => {
  it.each(["Hoàn tất", "Từ chối"])(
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
