import { violations } from "@fe-platform/ui/testing/axe";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { redirect } from "next/navigation";
import type { ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import {
  createAdjustmentAction,
  furtherItemsAction,
  walletNowAction,
} from "@/features/finance/adjustmentActions";
import { type AdjustmentRow, listAdjustments } from "@/lib/gateway/adjustments";
import {
  type OpenItemRow,
  listOpenItems,
} from "@/lib/gateway/reconciliationItems";
import { getPrincipal, getToken } from "@/lib/gateway/session";
import {
  AdjustmentReason,
  ReconciliationRule,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";

import AdjustmentsPage, { metadata } from "./page";

vi.mock("next/navigation", () => ({
  redirect: vi.fn(),
  notFound: vi.fn(),
  useRouter: () => ({ refresh: vi.fn() }),
}));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  getToken: vi.fn(),
}));
vi.mock("@/lib/gateway/adjustments", () => ({ listAdjustments: vi.fn() }));
vi.mock("@/lib/gateway/reconciliationItems", () => ({
  listOpenItems: vi.fn(),
}));
vi.mock("@/features/finance/adjustmentActions", () => ({
  createAdjustmentAction: vi.fn(),
  walletNowAction: vi.fn(),
  furtherItemsAction: vi.fn(),
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn() }),
}));

const correction = (
  id: string,
  over: Partial<AdjustmentRow>,
): AdjustmentRow => ({
  id,
  sellerId: "s-1",
  orderId: "",
  amount: 20000,
  reason: AdjustmentReason.WRONG_BOOKING,
  batchId: "",
  item: null,
  createdAt: "2026-12-01T17:30:00.000Z",
  ...over,
});
const corrections = [
  correction("1", { batchId: "sale:o-1", orderId: "o-1", amount: -5000 }),
  correction("2", {
    item: { rule: ReconciliationRule.COD_SHARE, subjectId: "o-2" },
    orderId: "o-2",
  }),
  correction("3", { reason: AdjustmentReason.DEBT_REPAID }),
  correction("4", { reason: AdjustmentReason.DEBT_WRITTEN_OFF }),
];
const openItem: OpenItemRow = {
  item: { rule: ReconciliationRule.UNDO_BATCH, subjectId: "o-9/u-9" },
  sellerId: "s-9",
  orderId: "o-9",
  proposedAmount: -1000,
  bookingMissing: false,
  compareAgain: false,
  accountErased: false,
  otherItemFirst: false,
  firstSeen: "2026-12-01T17:30:00.000Z",
};
const as = (...scopes: string[]) =>
  vi.mocked(getPrincipal).mockReturnValue({ id: "m", name: "m", scopes });

const page = async (sp: Record<string, string> = {}) =>
  (await AdjustmentsPage({
    searchParams: Promise.resolve(sp),
  })) as ReactElement;
const open = async (sp: Record<string, string> = {}) => {
  cleanup();
  return render(await page(sp));
};

beforeEach(() => {
  vi.clearAllMocks();
  as("wallet.view", "wallet.adjust", "order.view");
  vi.mocked(getToken).mockReturnValue("tok");
  vi.mocked(listAdjustments).mockResolvedValue({
    status: "ok",
    rows: corrections,
    nextCursor: "a2",
  });
  vi.mocked(listOpenItems).mockResolvedValue({
    status: "ok",
    rows: [openItem],
    nextCursor: "i2",
  });
  vi.mocked(walletNowAction).mockResolvedValue({
    ok: true,
    balance: 7000,
    corrections: [],
  });
  vi.mocked(furtherItemsAction).mockResolvedValue({ ok: true, items: [] });
  vi.mocked(createAdjustmentAction).mockResolvedValue({
    ok: true,
    message: "xong",
    settledItems: [],
  });
});
afterEach(cleanup);

const rowsOf = (caption: string) =>
  Array.from(
    screen.getByRole("table", { name: caption }).querySelectorAll("tbody tr"),
  ).map((row) => row.textContent ?? "");

describe("AdjustmentsPage", () => {
  it("lists the corrections of all and of one seller", async () => {
    await open();
    expect(listAdjustments).toHaveBeenCalledWith("", "");
    const rows = rowsOf("Các điều chỉnh đã ghi");
    expect(rows).toHaveLength(4);
    expect(rows[0]).toContain("-5.000đ");
    expect(rows[0]).toContain("Agora sửa một bút toán sai");
    expect(rows[0]).toContain("sale:o-1");
    expect(rows[1]).toContain("Phần Agora trả của đơn COD o-2");
    expect(rows[2]).toContain("Agora đã nhận tiền chuyển khoản để trả nợ");
    expect(rows[2]).toContain("Chuyển khoản của người bán");
    expect(rows[3]).toContain("Agora xóa nợ");
    expect(rows[3]).toContain("Khoản nợ");
    screen.getByText(/Sai lệch được đối soát mỗi đêm\./);
    expect(metadata.referrer).toBe("no-referrer");
    expect(await violations(document.body)).toEqual([]);

    await open({ seller: "s-1" });
    expect(listAdjustments).toHaveBeenLastCalledWith("s-1", "");
    expect(listOpenItems).toHaveBeenLastCalledWith({ sellerId: "s-1" }, "");
    expect(screen.getByLabelText("Mã người bán")).toHaveValue("s-1");
  });

  it("pages the open items beside the corrections", async () => {
    await open({ cursor: "a1" });
    const next = screen.getAllByRole("link", { name: "Trang sau" });
    expect(next.map((a) => a.getAttribute("href"))).toEqual([
      "/admin/adjustments?cursor=a1&items=i2&items_page=2",
      "/admin/adjustments?cursor=a2&back=a1&page=3",
    ]);
    await open({ cursor: "a1", items: "i2" });
    expect(listOpenItems).toHaveBeenLastCalledWith({ sellerId: "" }, "i2");
    expect(listAdjustments).toHaveBeenLastCalledWith("", "a1");
    expect(
      screen.getAllByRole("link", { name: "Trang sau" })[1],
    ).toHaveAttribute(
      "href",
      "/admin/adjustments?items=i2&cursor=a2&back=a1&page=3",
    );
  });

  it("tells no open items from a failed read", async () => {
    vi.mocked(listOpenItems).mockResolvedValue({
      status: "ok",
      rows: [],
      nextCursor: "",
    });
    await open();
    screen.getByText("Không có sai lệch nào cần điều chỉnh.");
    expect(rowsOf("Các điều chỉnh đã ghi")).toHaveLength(4);
    vi.mocked(listOpenItems).mockResolvedValue({ status: "unavailable" });
    await open();
    screen.getByText("Chưa tải được các sai lệch.");
    screen.getByRole("button", { name: "Thử lại" });
    expect(
      screen.queryByText("Không có sai lệch nào cần điều chỉnh."),
    ).toBeNull();
    expect(rowsOf("Các điều chỉnh đã ghi")).toHaveLength(4);
  });

  it("tells an empty list from a failed read", async () => {
    vi.mocked(listAdjustments).mockResolvedValue({
      status: "ok",
      rows: [],
      nextCursor: "",
    });
    await open();
    screen.getByText("Chưa có điều chỉnh nào.");
    vi.mocked(listAdjustments).mockResolvedValue({ status: "unavailable" });
    await open();
    screen.getByText("Chưa tải được danh sách điều chỉnh.");
    screen.getByRole("button", { name: "Thử lại" });
    expect(screen.queryByText("Chưa có điều chỉnh nào.")).toBeNull();
  });

  it("keeps the open correction and its key", async () => {
    const { rerender } = await open();
    fireEvent.click(screen.getByRole("button", { name: "Sửa sai lệch" }));
    await waitFor(() =>
      expect(screen.getByRole("dialog")).toHaveTextContent("7.000đ"),
    );
    vi.mocked(listOpenItems).mockResolvedValue({ status: "unavailable" });
    vi.mocked(listAdjustments).mockResolvedValue({ status: "unavailable" });
    rerender(await page());
    fireEvent.click(screen.getByRole("button", { name: "Tiếp tục" }));
    fireEvent.click(
      screen.getByRole("button", { name: "Xác nhận điều chỉnh" }),
    );
    await waitFor(() => expect(createAdjustmentAction).toHaveBeenCalled());
    expect(vi.mocked(createAdjustmentAction).mock.calls[0]?.[0]).toMatchObject({
      sellerId: "s-9",
      amount: -1000,
      expectedBalance: 7000,
      key: expect.any(String),
    });
  });

  it("calls nothing without wallet.adjust or a session", async () => {
    as("wallet.view");
    await open();
    screen.getByText("Không có quyền");
    vi.mocked(getPrincipal).mockReturnValue(null);
    await page();
    expect(redirect).toHaveBeenCalledWith(
      `/login?returnUrl=${encodeURIComponent("/admin/adjustments")}`,
    );
    expect(listAdjustments).not.toHaveBeenCalled();
    expect(listOpenItems).not.toHaveBeenCalled();
  });
});
