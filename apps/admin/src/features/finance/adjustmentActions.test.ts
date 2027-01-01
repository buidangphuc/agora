import { revalidatePath } from "next/cache";
import { redirect } from "next/navigation";
import { beforeEach, describe, expect, it, vi } from "vitest";

import {
  type AdjustmentRow,
  createAdjustment,
  listAdjustments,
} from "@/lib/gateway/adjustments";
import { listOpenItems } from "@/lib/gateway/reconciliationItems";
import { getPrincipal, getToken } from "@/lib/gateway/session";
import { getSellerBalance } from "@/lib/gateway/wallets";
import {
  AdjustmentReason,
  ReconciliationRule,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";

import {
  createAdjustmentAction,
  furtherItemsAction,
  walletNowAction,
} from "./adjustmentActions";

vi.mock("next/navigation", () => ({ redirect: vi.fn() }));
vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  getToken: vi.fn(),
}));
vi.mock("@/lib/gateway/adjustments", () => ({
  createAdjustment: vi.fn(),
  listAdjustments: vi.fn(),
}));
vi.mock("@/lib/gateway/reconciliationItems", () => ({
  listOpenItems: vi.fn(),
}));
vi.mock("@/lib/gateway/wallets", () => ({ getSellerBalance: vi.fn() }));

const input = {
  key: "k-1",
  sellerId: "s-1",
  amount: -20000,
  reason: AdjustmentReason.WRONG_BOOKING,
  expectedBalance: 475000,
  batchId: "sale:o-1",
};
const PATHS = [
  "/admin/wallets",
  "/admin/debts",
  "/admin/adjustments",
  "/admin/payments",
];
const as = (...scopes: string[]) =>
  vi.mocked(getPrincipal).mockReturnValue({ id: "m", name: "m", scopes });
const correction = (id: string): AdjustmentRow => ({
  id,
  sellerId: "s-1",
  orderId: "",
  amount: 20000,
  reason: AdjustmentReason.DEBT_REPAID,
  batchId: "",
  item: null,
  createdAt: "2026-12-01T17:30:00.000Z",
});

beforeEach(() => {
  vi.clearAllMocks();
  as("wallet.view", "wallet.adjust");
  vi.mocked(getToken).mockReturnValue("tok");
  vi.mocked(createAdjustment).mockResolvedValue({
    status: "ok",
    alreadyBooked: false,
    settledItems: [],
  });
  vi.mocked(getSellerBalance).mockResolvedValue({
    status: "ok",
    balance: -20000,
    withdrawable: 0,
    held: 0,
    heldForRulings: 0,
    debt: null,
  });
  vi.mocked(listAdjustments).mockResolvedValue({
    status: "ok",
    rows: Array.from({ length: 7 }, (_, i) => correction(`a${i}`)),
    nextCursor: "",
  });
});

describe("the actions of a correction", () => {
  it("asks for wallet.adjust", async () => {
    as("wallet.view");
    expect(await createAdjustmentAction(input, "o-1")).toEqual({
      ok: false,
      error: "Bạn không có quyền thực hiện thao tác này.",
    });
    expect(await walletNowAction("s-1")).toEqual({ ok: false });
    expect(await furtherItemsAction("s-1", "o-1")).toEqual({ ok: false });
    expect(createAdjustment).not.toHaveBeenCalled();
    expect(getSellerBalance).not.toHaveBeenCalled();
    expect(listOpenItems).not.toHaveBeenCalled();
    vi.mocked(getPrincipal).mockReturnValue(null);
    await createAdjustmentAction(input, "o-1");
    expect(redirect).toHaveBeenCalledWith(
      `/login?returnUrl=${encodeURIComponent("/admin/adjustments")}`,
    );
  });

  it("checks the values before a call", async () => {
    for (const [over, order] of [
      [{ amount: 0 }, "o-1"],
      [{ expectedBalance: undefined }, "o-1"],
      [{ key: "a b" }, "o-1"],
      [{ reason: AdjustmentReason.DEBT_REPAID }, "o-1"],
      [
        {
          alsoSettles: [
            { rule: ReconciliationRule.COD_SHARE, subjectId: "o-1" },
          ],
        },
        "",
      ],
    ] as const) {
      expect(
        await createAdjustmentAction({ ...input, ...over } as never, order),
      ).toEqual({
        ok: false,
        error: "Dữ liệu không hợp lệ; ví không thay đổi.",
      });
    }
    expect(createAdjustment).not.toHaveBeenCalled();
  });

  it("books, says so and reads the pages again", async () => {
    expect(await createAdjustmentAction(input, "o-1")).toEqual({
      ok: true,
      message: "Đã ghi điều chỉnh.",
      settledItems: [],
    });
    expect(createAdjustment).toHaveBeenCalledWith(input);
    expect(vi.mocked(revalidatePath).mock.calls.map((c) => c[0])).toEqual(
      PATHS,
    );
    const settled = [{ rule: ReconciliationRule.COD_SHARE, subjectId: "o-1" }];
    vi.mocked(createAdjustment).mockResolvedValue({
      status: "ok",
      alreadyBooked: true,
      settledItems: settled,
    });
    expect(await createAdjustmentAction(input, "o-1")).toEqual({
      ok: true,
      message: "Điều chỉnh này đã được ghi ở lần gửi trước.",
      settledItems: settled,
    });
  });

  it("names every refusal of a correction", async () => {
    const texts = {
      key_taken:
        "Lần gửi này trùng với một điều chỉnh khác. Hãy mở lại biểu mẫu.",
      target_unknown:
        "Không tìm thấy người bán hoặc bút toán này, hoặc sai lệch chưa được hai lần đối soát xác nhận.",
      already_made:
        "Bút toán hoặc sai lệch này đã được điều chỉnh, hoặc đơn đã được điều chỉnh sau lần đối soát gần nhất. Hãy xem Điều chỉnh ví của người bán này.",
      other_item_open:
        "Đơn này còn sai lệch khác chưa sửa. Hãy sửa sai lệch đó trước, rồi chạy lại đối soát.",
      booking_missing:
        "Khoản này chưa được ghi vào ví. Hãy gửi lại sự kiện, không điều chỉnh ví.",
      payout_open:
        "Người bán còn yêu cầu rút tiền chưa xong. Hãy xử lý yêu cầu đó trước.",
      balance_changed:
        "Số dư ví đã đổi sau khi mở biểu mẫu. Hãy xem số dư mới và các điều chỉnh gần đây trước khi xác nhận lại.",
      above_debt: "Không thể xóa nhiều hơn khoản nợ hiện tại.",
      seller_erased: "Người bán đã xóa tài khoản, không thể cộng tiền.",
      forbidden:
        "Bạn không có quyền điều chỉnh ví này. Không ai được tự điều chỉnh ví của mình.",
      invalid: "Dữ liệu không hợp lệ; ví không thay đổi.",
    } as const;
    const rereads = [
      "above_debt",
      "already_made",
      "other_item_open",
      "balance_changed",
      "payout_open",
    ];
    for (const [status, error] of Object.entries(texts)) {
      vi.mocked(revalidatePath).mockClear();
      vi.mocked(createAdjustment).mockResolvedValue({
        status: status as keyof typeof texts,
      });
      expect(await createAdjustmentAction(input, "o-1")).toEqual({
        ok: false,
        error,
        ...(status === "balance_changed" ? { balanceChanged: true } : {}),
      });
      expect(vi.mocked(revalidatePath).mock.calls.length).toBe(
        rereads.includes(status) ? 4 : 0,
      );
    }
    expect(new Set(Object.values(texts)).size).toBe(11);
  });

  it("says nothing about the wallet after no answer", async () => {
    for (const status of ["unavailable", "unknown"] as const) {
      vi.mocked(revalidatePath).mockClear();
      vi.mocked(createAdjustment).mockResolvedValue({ status });
      expect(await createAdjustmentAction(input, "o-1")).toEqual({
        ok: false,
        unanswered: true,
        error:
          "Chưa nhận được kết quả. Hãy bấm Gửi lại ngay trên biểu mẫu này để không ghi hai lần. Nếu đã đóng, hãy xem Điều chỉnh ví của người bán này trước khi ghi lại.",
      });
      expect(revalidatePath).toHaveBeenCalledTimes(4);
    }
    vi.mocked(createAdjustment).mockResolvedValue({
      status: "unauthenticated",
    });
    await createAdjustmentAction(input, "o-1");
    expect(redirect).toHaveBeenCalled();
  });

  it("reads the balance before the corrections", async () => {
    let answer: () => void = () => {};
    vi.mocked(getSellerBalance).mockReturnValue(
      new Promise((resolve) => {
        answer = () =>
          resolve({
            status: "ok",
            balance: -20000,
            withdrawable: 0,
            held: 0,
            heldForRulings: 0,
            debt: null,
          });
      }),
    );
    const now = walletNowAction("s-1");
    await Promise.resolve();
    expect(listAdjustments).not.toHaveBeenCalled();
    answer();
    const result = await now;
    expect(listAdjustments).toHaveBeenCalledWith("s-1", "");
    expect(result).toMatchObject({ ok: true, balance: -20000 });
    expect(result.ok && result.corrections).toHaveLength(5);

    vi.mocked(listAdjustments).mockClear();
    vi.mocked(getSellerBalance).mockResolvedValue({ status: "unavailable" });
    expect(await walletNowAction("s-1")).toEqual({ ok: false });
    expect(listAdjustments).not.toHaveBeenCalled();

    vi.mocked(getSellerBalance).mockResolvedValue({
      status: "ok",
      balance: 0,
      withdrawable: 0,
      held: 0,
      heldForRulings: 0,
      debt: null,
    });
    vi.mocked(listAdjustments).mockResolvedValue({ status: "unavailable" });
    expect(await walletNowAction("s-1")).toEqual({ ok: false });
  });

  it("offers the booked items of the three rules", async () => {
    const row = (rule: ReconciliationRule, bookingMissing = false) => ({
      item: { rule, subjectId: `o-1/${rule}` },
      sellerId: "s-1",
      orderId: "o-1",
      proposedAmount: 0,
      bookingMissing,
      compareAgain: false,
      accountErased: false,
      otherItemFirst: false,
      firstSeen: "",
    });
    vi.mocked(listOpenItems).mockResolvedValue({
      status: "ok",
      nextCursor: "",
      rows: [
        row(ReconciliationRule.SETTLEMENT_ENTRY),
        row(ReconciliationRule.COD_SHARE, true),
        row(ReconciliationRule.UNDO_BATCH),
        row(ReconciliationRule.ORDER_ZERO),
        row(ReconciliationRule.PAYOUT_ENTRY),
      ],
    });
    expect(await furtherItemsAction("s-1", "o-1")).toEqual({
      ok: true,
      items: [
        row(ReconciliationRule.SETTLEMENT_ENTRY).item,
        row(ReconciliationRule.UNDO_BATCH).item,
      ],
    });
    expect(listOpenItems).toHaveBeenCalledWith(
      { sellerId: "s-1", orderId: "o-1" },
      "",
      100,
    );
    vi.mocked(listOpenItems).mockResolvedValue({ status: "unavailable" });
    expect(await furtherItemsAction("s-1", "o-1")).toEqual({ ok: false });
  });
});
