import { GoodwillReason } from "@fe-platform/contract/platform/order/v1/order_pb";
import { revalidatePath } from "next/cache";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { createGoodwillRefund } from "@/lib/gateway/orders";
import { getPrincipal } from "@/lib/gateway/session";

import { createGoodwillRefundAction } from "./goodwillActions";

vi.mock("@/lib/gateway/orders", () => ({ createGoodwillRefund: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({ getPrincipal: vi.fn() }));
vi.mock("@fe-platform/session/guest-guard", () => ({
  redirectGuestToLogin: vi.fn(() => {
    throw new Error("NEXT_REDIRECT");
  }),
}));

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue({
    id: "m",
    name: "m",
    scopes: ["payment.refund"],
  });
  vi.mocked(createGoodwillRefund).mockResolvedValue({ status: "ok" });
});

const LATE = GoodwillReason.LATE_DELIVERY;

const ask = () =>
  createGoodwillRefundAction("o1", "id-1", 1000, 0, LATE, "x", "seller");

describe("goodwill refund actions", () => {
  it("asks for payment.refund", async () => {
    vi.mocked(getPrincipal).mockReturnValueOnce({
      id: "m",
      name: "m",
      scopes: ["payment.view", "admin"],
    });
    expect((await ask()).ok).toBe(false);
    vi.mocked(getPrincipal).mockReturnValueOnce(null);
    await expect(ask()).rejects.toThrow("NEXT_REDIRECT");
    expect(createGoodwillRefund).not.toHaveBeenCalled();
  });

  it("refunds with the trimmed note and reloads both pages", async () => {
    expect(
      await createGoodwillRefundAction(
        "o1",
        "id-1",
        0,
        32000,
        LATE,
        " Lỗi ",
        "seller",
      ),
    ).toEqual({
      ok: true,
      message:
        "Đã chấp nhận hoàn tiền. Khoản hoàn hiện ở trang thanh toán khi hệ thống thanh toán ghi nhận.",
    });
    expect(createGoodwillRefund).toHaveBeenCalledWith(
      "o1",
      "id-1",
      0,
      32000,
      LATE,
      "Lỗi",
      "seller",
    );
    expect(revalidatePath).toHaveBeenCalledWith("/admin/payments");
    expect(revalidatePath).toHaveBeenCalledWith("/admin/orders/o1");
  });

  it("says who pays the cash of a cash order", async () => {
    vi.mocked(createGoodwillRefund).mockResolvedValue({
      status: "ok",
      cash: { returnId: "r-9", money: 20000 },
    });
    vi.mocked(getPrincipal).mockReturnValueOnce({
      id: "m",
      name: "m",
      scopes: ["payment.refund", "return.view"],
    });
    expect(await ask()).toEqual({
      ok: true,
      message:
        "Đã chấp nhận hoàn tiền. Người bán cần trả 20.000đ tiền mặt cho người mua; theo dõi ở yêu cầu r-9 trên trang đơn hàng.",
    });
    expect(await ask()).toEqual({
      ok: true,
      message:
        "Đã chấp nhận hoàn tiền. Người bán cần trả 20.000đ tiền mặt cho người mua.",
    });

    vi.mocked(createGoodwillRefund).mockResolvedValue({
      status: "ok",
      cash: { returnId: "r-9", money: 0 },
    });
    expect(await ask()).toEqual({
      ok: true,
      message:
        "Đã chấp nhận hoàn tiền. Người mua nhận lại bằng xu, không có tiền mặt phải trả.",
    });
  });

  it("sends who bears the refund", async () => {
    expect(
      await createGoodwillRefundAction(
        "o1",
        "id-1",
        1000,
        0,
        LATE,
        "x",
        "agora",
      ),
    ).toEqual({
      ok: true,
      message:
        "Đã chấp nhận hoàn tiền. Khoản hoàn hiện ở trang thanh toán khi hệ thống thanh toán ghi nhận. Agora bù cho người bán số tiền này.",
    });
    expect(createGoodwillRefund).toHaveBeenLastCalledWith(
      "o1",
      "id-1",
      1000,
      0,
      LATE,
      "x",
      "agora",
    );
  });

  it("checks the values before a call", async () => {
    const bad: unknown[][] = [
      ["", "id-1", 1000, 0, LATE, "x", "seller"],
      ["o1", "", 1000, 0, LATE, "x", "seller"],
      ["o1", "a b", 1000, 0, LATE, "x", "seller"],
      ["o1", "i".repeat(65), 1000, 0, LATE, "x", "seller"],
      ["o1", "id-1", 0, 0, LATE, "x", "seller"],
      ["o1", "id-1", -1, 1000, LATE, "x", "seller"],
      ["o1", "id-1", 1000, -1, LATE, "x", "seller"],
      ["o1", "id-1", 1.5, 0, LATE, "x", "seller"],
      ["o1", "id-1", 0, Number.NaN, LATE, "x", "seller"],
      ["o1", "id-1", "1000", 0, LATE, "x", "seller"],
      ["o1", "id-1", 1000, "0", LATE, "x", "seller"],
      ["o1", "id-1", 1000, 0, GoodwillReason.OTHER, "  ", "seller"],
      ["o1", "id-1", 1000, 0, LATE, "a".repeat(501), "seller"],
      ["o1", "id-1", 1000, 0, LATE, null, "seller"],
      ["o1", "id-1", 1000, 0, LATE, "x"],
      ["o1", "id-1", 1000, 0, LATE, "x", ""],
      ["o1", "id-1", 1000, 0, LATE, "x", "buyer"],
      ["o1", "id-1", 1000, 0, GoodwillReason.UNSPECIFIED, "x", "seller"],
      ["o1", "id-1", 1000, 0, 99, "x", "seller"],
    ];
    for (const args of bad) {
      const res = await createGoodwillRefundAction(
        ...(args as Parameters<typeof createGoodwillRefundAction>),
      );
      expect(res.ok).toBe(false);
    }
    expect(createGoodwillRefund).not.toHaveBeenCalled();
  });

  it("names what is left and when to cancel", async () => {
    vi.mocked(createGoodwillRefund).mockResolvedValue({
      status: "above_rest",
      goodsLeft: 97000,
      shippingLeft: 32000,
    });
    const above = await ask();
    expect(above).toMatchObject({ ok: false, stale: true });
    expect(above.ok ? "" : above.error).toContain("97.000đ tiền hàng");
    expect(above.ok ? "" : above.error).toContain("32.000đ phí vận chuyển");
    expect(above.ok ? "" : above.error).toContain(
      "Phần đang có yêu cầu (đơn tiền mặt: cả yêu cầu đã từ chối) không tính vào đây.",
    );

    vi.mocked(createGoodwillRefund).mockResolvedValue({
      status: "cancel_instead",
    });
    const cancel = await ask();
    expect(cancel.ok ? "" : cancel.error).toBe(
      "Đơn chưa gửi và khoản hoàn này không để lại gì để giao. Hãy hủy đơn, hoặc nhập số tiền nhỏ hơn.",
    );
  });

  it("names both the amount and the bearer when the refund id is taken", async () => {
    vi.mocked(createGoodwillRefund).mockResolvedValue({ status: "id_taken" });
    const res = await ask();
    expect(res.ok ? "" : res.error).toContain("số tiền hoặc người chịu khác");
  });

  it.each([
    ["not_refundable", true],
    ["id_taken", true],
    ["refused", true],
    ["invalid", false],
    ["not_found", false],
    ["forbidden", false],
    ["unavailable", true],
    ["unknown", true],
  ] as const)("explains the answer %s", async (status, reloads) => {
    vi.mocked(createGoodwillRefund).mockResolvedValue({ status });
    const res = await ask();
    expect(res).toMatchObject({ ok: false, error: expect.any(String) });
    expect(revalidatePath).toHaveBeenCalledTimes(reloads ? 2 : 0);
  });

  it("sends an expired session to the login", async () => {
    vi.mocked(createGoodwillRefund).mockResolvedValue({
      status: "unauthenticated",
    });
    await expect(ask()).rejects.toThrow("NEXT_REDIRECT");
  });
});
